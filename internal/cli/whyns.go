package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"

	"github.com/beomzh/kubekaze/internal/events"
	"github.com/beomzh/kubekaze/internal/status"
	"github.com/beomzh/kubekaze/internal/term"
	"github.com/beomzh/kubekaze/internal/why"
)

// nsRef reports whether ref names a namespace: "ns/x", "namespace/x",
// "project/x", or "ns"/"namespaces" for every terminating one.
func nsRef(ref string) (name string, all, ok bool) {
	k, n, hasName := strings.Cut(ref, "/")
	switch strings.ToLower(k) {
	case "ns", "namespace", "namespaces", "project", "projects":
		if !hasName {
			return "", true, true
		}
		return n, false, n != ""
	}
	return "", false, false
}

// nsContent is what is still inside a namespace and which API groups did not answer.
type nsContent struct {
	Remaining   []why.NsObject
	Unavailable []string
	APIServices []why.APIServiceInfo
}

// virtualGroups are API groups whose objects are generated on the fly (OLM
// lists every catalog package in every namespace): never what blocks a deletion.
var virtualGroups = map[string]bool{"packages.operators.coreos.com": true}

// unavailableAPIServices reads the APIService objects of the groups that did not answer.
func unavailableAPIServices(ctx context.Context, cs kubernetes.Interface, groups []string) []why.APIServiceInfo {
	raw, err := cs.Discovery().RESTClient().Get().AbsPath("/apis/apiregistration.k8s.io/v1/apiservices").DoRaw(ctx)
	if err != nil {
		return nil
	}
	var l struct {
		Items []struct {
			Metadata struct{ Name string } `json:"metadata"`
			Spec     struct {
				Service *struct{ Namespace, Name string } `json:"service"`
			} `json:"spec"`
			Status struct {
				Conditions []struct{ Type, Status, Reason, Message string } `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if json.Unmarshal(raw, &l) != nil {
		return nil
	}
	want := map[string]bool{}
	for _, g := range groups {
		want[g] = true
	}
	var out []why.APIServiceInfo
	for _, it := range l.Items {
		// APIService names are <version>.<group>, the failed groups are <group>/<version>
		gv := ""
		if v, g, ok := strings.Cut(it.Metadata.Name, "."); ok {
			gv = g + "/" + v
		}
		if !want[gv] {
			continue
		}
		info := why.APIServiceInfo{Name: it.Metadata.Name}
		if it.Spec.Service != nil {
			info.Service = it.Spec.Service.Namespace + "/" + it.Spec.Service.Name
		}
		for _, c := range it.Status.Conditions {
			if c.Type == "Available" && c.Status != "True" {
				info.Reason, info.Message = c.Reason, c.Message
			}
		}
		out = append(out, info)
	}
	return out
}

type nsReport struct {
	Namespace  string            `json:"namespace"`
	Phase      string            `json:"phase"`
	Deleting   string            `json:"deletingFor,omitempty"`
	Conditions []nsConditionView `json:"conditions,omitempty"`
	Remaining  map[string]int    `json:"remaining,omitempty"`
	Findings   []status.Finding  `json:"findings,omitempty"` // an active namespace: what is unhealthy in it
	Skipped    []string          `json:"skipped,omitempty"`  // kinds that could not be read
	Causes     []why.Cause       `json:"causes"`
	Healthy    bool              `json:"healthy"`
}

type nsConditionView struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// skippedKinds are resource types not listed when looking inside a namespace:
// events are numerous and never what blocks a deletion.
var skippedKinds = map[string]bool{"events": true}

// readNamespace lists what is left in ns, metadata only, and which API groups
// failed discovery. a.nsFn replaces it in tests.
func (a *app) readNamespace(ctx context.Context, cs kubernetes.Interface, ns string) (nsContent, error) {
	if a.nsFn != nil {
		return a.nsFn(ctx, ns)
	}
	var out nsContent
	lists, err := cs.Discovery().ServerPreferredNamespacedResources()
	var failed *discovery.ErrGroupDiscoveryFailed
	if errors.As(err, &failed) {
		for gv := range failed.Groups {
			out.Unavailable = append(out.Unavailable, gv.String())
		}
		sort.Strings(out.Unavailable)
		out.APIServices = unavailableAPIServices(ctx, cs, out.Unavailable)
	} else if err != nil {
		return out, fmt.Errorf("discovering API resources: %w", err)
	}
	cfg, err := a.opts.REST()
	if err != nil {
		return out, err
	}
	cfg = rest.CopyConfig(cfg)
	cfg.WarningHandler = rest.NoWarnings{} // deprecation notices of the cluster are not our output
	mc, err := metadata.NewForConfig(cfg)
	if err != nil {
		return out, err
	}
	type target struct {
		gvr  schema.GroupVersionResource
		kind string
	}
	var targets []target
	for _, l := range lists {
		gv, perr := schema.ParseGroupVersion(l.GroupVersion)
		if perr != nil {
			continue
		}
		for _, r := range l.APIResources {
			if strings.Contains(r.Name, "/") || skippedKinds[r.Name] || virtualGroups[gv.Group] || !hasVerb(r.Verbs, "list") {
				continue
			}
			targets = append(targets, target{gv.WithResource(r.Name), r.Kind})
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			l, err := mc.Resource(t.gvr).Namespace(ns).List(ctx, metav1.ListOptions{Limit: 500})
			if err != nil {
				return // not allowed or not served: nothing to report from it
			}
			mu.Lock()
			defer mu.Unlock()
			for _, it := range l.Items {
				o := why.NsObject{Kind: t.kind, Name: it.Name, Finalizers: it.Finalizers}
				if it.DeletionTimestamp != nil {
					o.Deleting, o.Since = true, it.DeletionTimestamp.Time
				}
				out.Remaining = append(out.Remaining, o)
			}
		}()
	}
	wg.Wait()
	sort.Slice(out.Remaining, func(i, j int) bool {
		if out.Remaining[i].Kind != out.Remaining[j].Kind {
			return out.Remaining[i].Kind < out.Remaining[j].Kind
		}
		return out.Remaining[i].Name < out.Remaining[j].Name
	})
	return out, nil
}

func hasVerb(verbs metav1.Verbs, v string) bool {
	for _, x := range verbs {
		if x == v {
			return true
		}
	}
	return false
}

func (a *app) buildNsReport(ctx context.Context, cs kubernetes.Interface, ns *corev1.Namespace, now time.Time) (*nsReport, error) {
	r := &nsReport{Namespace: ns.Name, Phase: string(ns.Status.Phase)}
	if r.Phase == "" {
		r.Phase = "Active"
	}
	if since, ok := why.Terminating(ns); ok {
		r.Phase = "Terminating"
		r.Deleting = events.Age(now.Sub(since))
		for _, c := range ns.Status.Conditions {
			t := string(c.Type)
			if c.Status == corev1.ConditionTrue && (strings.HasPrefix(t, "NamespaceDeletion") || t == "NamespaceContentRemaining" || t == "NamespaceFinalizersRemaining") {
				r.Conditions = append(r.Conditions, nsConditionView{Type: string(c.Type), Status: string(c.Status), Message: why.Shorten(c.Message, 240)})
			}
		}
		content, err := a.readNamespace(ctx, cs, ns.Name)
		if err != nil {
			fmt.Fprintln(a.err, a.pal.Dim("note: could not look inside the namespace: "+err.Error()))
		}
		r.Remaining = map[string]int{}
		for _, o := range content.Remaining {
			r.Remaining[o.Kind]++
		}
		r.Causes = why.DiagnoseNamespace(why.NamespaceEvidence{Namespace: ns, Remaining: content.Remaining, Unavailable: content.Unavailable, APIServices: content.APIServices, Now: now})
		r.Healthy = len(r.Causes) == 0
		return r, nil
	}
	// An active namespace: report what is unhealthy in it, like status does.
	in, skipped, unchecked := a.collect(ctx, cs, ns.Name, false)
	in.Nodes = nil
	r.Findings = status.Analyze(in)
	r.Skipped = skipped
	r.Healthy = len(r.Findings) == 0
	if apierrors.IsUnauthorized(unchecked) {
		return nil, notLoggedIn(unchecked)
	}
	if r.Healthy && unchecked != nil {
		return nil, fmt.Errorf("could not check namespace %s, so this is not a healthy result: %w", ns.Name, unchecked)
	}
	return r, nil
}

// whyNamespaces explains one namespace, or every terminating one.
func (a *app) whyNamespaces(ctx context.Context, cs kubernetes.Interface, name string, all bool) error {
	var list []corev1.Namespace
	if all {
		l, err := cs.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("listing namespaces: %w", err)
		}
		for _, n := range l.Items {
			if _, ok := why.Terminating(&n); ok {
				list = append(list, n)
			}
		}
		if len(list) == 0 {
			if a.output == "json" {
				fmt.Fprintln(a.out, "[]")
				return nil
			}
			fmt.Fprintf(a.out, "%s No namespace is terminating.\n", a.pal.Green("OK"))
			return nil
		}
	} else {
		n, err := cs.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return fmt.Errorf("getting namespace %s: %w", name, err)
		}
		list = []corev1.Namespace{*n}
	}
	now := time.Now()
	reports := make([]*nsReport, 0, len(list))
	for i := range list {
		r, err := a.buildNsReport(ctx, cs, &list[i], now)
		if err != nil {
			return err
		}
		reports = append(reports, r)
	}
	a.mask(reports)
	if a.output == "json" {
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		if !all {
			err := enc.Encode(reports[0])
			if err == nil && !reports[0].Healthy {
				return exitCodeError{code: exitProblems}
			}
			return err
		}
		return enc.Encode(reports)
	}
	bad := false
	for i, r := range reports {
		if i > 0 {
			fmt.Fprintln(a.out)
		}
		a.printNsReport(r)
		bad = bad || !r.Healthy
	}
	if bad {
		return exitCodeError{code: exitProblems}
	}
	return nil
}

func (a *app) printNsReport(r *nsReport) {
	st := r.Phase
	if r.Healthy {
		st = a.pal.Green(st)
	} else {
		st = a.pal.Red(st)
	}
	head := fmt.Sprintf("%s %s   %s", a.pal.Bold("Namespace"), term.SafeText(r.Namespace), st)
	if r.Deleting != "" {
		head += "   deleting for " + r.Deleting
	}
	fmt.Fprintln(a.out, head)
	if len(r.Conditions) > 0 {
		fmt.Fprintln(a.out)
		fmt.Fprintln(a.out, a.pal.Bold("Conditions"))
		rows := make([][]cell, 0, len(r.Conditions))
		for _, c := range r.Conditions {
			rows = append(rows, []cell{plain(c.Type), plain(c.Status), plain(c.Message)})
		}
		table(a.out, []string{"TYPE", "STATUS", "MESSAGE"}, rows)
	}
	if len(r.Remaining) > 0 {
		fmt.Fprintln(a.out)
		fmt.Fprintln(a.out, a.pal.Bold("Still in the namespace"))
		kinds := make([]string, 0, len(r.Remaining))
		for k := range r.Remaining {
			kinds = append(kinds, k)
		}
		sort.Strings(kinds)
		rows := make([][]cell, 0, len(kinds))
		for _, k := range kinds {
			rows = append(rows, []cell{plain(k), plain(fmt.Sprint(r.Remaining[k]))})
		}
		table(a.out, []string{"KIND", "COUNT"}, rows)
	}
	fmt.Fprintln(a.out)
	if r.Phase == "Active" {
		a.printFindings(r.Findings, r.Namespace, len(r.Skipped) > 0)
		for _, s := range r.Skipped {
			fmt.Fprintln(a.err, a.pal.Dim("skipped "+s))
		}
		return
	}
	if r.Healthy {
		fmt.Fprintf(a.out, "%s Nothing is holding this namespace; it was deleted only moments ago or is about to finish.\n", a.pal.Green("OK"))
		return
	}
	fmt.Fprintln(a.out, a.pal.Bold("Why it does not finish (most likely first)"))
	a.printCauses(r.Causes)
}
