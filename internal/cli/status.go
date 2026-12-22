package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/beomzh/kubekaze/internal/status"
)

// exitProblems is returned by "status" when problems were found, so scripts
// can tell "unhealthy" (3) from "error" (1).
const exitProblems = 3

func (a *app) newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show only what is unhealthy in a namespace or the whole cluster",
		Long: `Show only what is unhealthy: failing pods, workloads below their desired
replicas, NotReady nodes, failed jobs and stuck volume claims. Healthy objects
are hidden. Exit code: 0 healthy, 3 problems found, 1 error.

  kubekaze status          current namespace
  kubekaze status -A       whole cluster (nodes included when permitted)
  kubekaze status -A -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return a.runStatus(cmd.Context()) },
	}
	a.noRedactFlag(cmd)
	return cmd
}

type listFn func() error

// The returned error is set when "no findings" must not be read as "healthy":
// something failed for another reason than permissions, or nothing at all could
// be listed.
func (a *app) collect(ctx context.Context, cs kubernetes.Interface, ns string, all bool) (status.Input, []string, error) {
	in := status.Input{Now: time.Now()}
	var skipped []string
	var failed, denied error
	read := 0 // workload, pod and claim lists that worked
	note := func(what string, err error) {
		if apierrors.IsForbidden(err) {
			skipped = append(skipped, what+" (forbidden)")
			denied = err
			return
		}
		skipped = append(skipped, fmt.Sprintf("%s (%v)", what, err))
		// Expired or missing credentials explain every other failure.
		if failed == nil || apierrors.IsUnauthorized(err) {
			failed = err
		}
	}
	run := func(what string, fn listFn) {
		if err := fn(); err != nil {
			note(what, err)
		}
	}
	object := func(what string, fn listFn) {
		if err := fn(); err != nil {
			note(what, err)
			return
		}
		read++
	}
	lo := metav1.ListOptions{}
	object("pods", func() error {
		l, err := cs.CoreV1().Pods(ns).List(ctx, lo)
		if err == nil {
			in.Pods = l.Items
		}
		return err
	})
	object("deployments", func() error {
		l, err := cs.AppsV1().Deployments(ns).List(ctx, lo)
		if err == nil {
			in.Deployments = l.Items
		}
		return err
	})
	object("statefulsets", func() error {
		l, err := cs.AppsV1().StatefulSets(ns).List(ctx, lo)
		if err == nil {
			in.StatefulSets = l.Items
		}
		return err
	})
	object("daemonsets", func() error {
		l, err := cs.AppsV1().DaemonSets(ns).List(ctx, lo)
		if err == nil {
			in.DaemonSets = l.Items
		}
		return err
	})
	object("jobs", func() error {
		l, err := cs.BatchV1().Jobs(ns).List(ctx, lo)
		if err == nil {
			in.Jobs = l.Items
		}
		return err
	})
	object("persistentvolumeclaims", func() error {
		l, err := cs.CoreV1().PersistentVolumeClaims(ns).List(ctx, lo)
		if err == nil {
			in.PVCs = l.Items
		}
		return err
	})
	run("namespaces", func() error {
		if all {
			l, err := cs.CoreV1().Namespaces().List(ctx, lo)
			if err == nil {
				in.Namespaces = l.Items
			}
			return err
		}
		n, err := cs.CoreV1().Namespaces().Get(ctx, ns, metav1.GetOptions{})
		if err == nil {
			in.Namespaces = []corev1.Namespace{*n}
		}
		if apierrors.IsNotFound(err) {
			return nil // a namespace that does not exist cannot be terminating
		}
		return err
	})
	run("helm releases", func() error {
		rs, err := a.listHelm(ctx, ns, "")
		in.Helm = rs
		return err
	})
	// Nodes are cluster-wide, so they are checked in every scope. Users who may
	// not list nodes (typical on OpenShift) are skipped quietly unless -A was asked.
	if err := func() error {
		l, err := cs.CoreV1().Nodes().List(ctx, lo)
		if err == nil {
			in.Nodes = l.Items
		}
		return err
	}(); err != nil && (all || !apierrors.IsForbidden(err)) {
		note("nodes", err)
	}
	if failed == nil && read == 0 {
		failed = denied
	}
	return in, skipped, failed
}

// notLoggedIn says what to do about rejected credentials.
func notLoggedIn(err error) error {
	return fmt.Errorf("the cluster rejected your credentials (%w); log in again (for example: oc login) or choose another context with kubekaze ctx", err)
}

func (a *app) runStatus(ctx context.Context) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	ns, err := a.opts.NamespaceOrAll()
	if err != nil {
		return err
	}
	scope := ns
	if a.opts.AllNamespaces {
		scope = "all namespaces"
	}
	in, skipped, unchecked := a.collect(ctx, cs, ns, a.opts.AllNamespaces)
	findings := status.Analyze(in)
	if apierrors.IsUnauthorized(unchecked) {
		return notLoggedIn(unchecked)
	}
	if len(findings) == 0 && unchecked != nil {
		for _, s := range skipped {
			fmt.Fprintln(a.err, a.pal.Dim("skipped "+s))
		}
		return fmt.Errorf("could not check %s, so this is not a healthy result: %w", scope, unchecked)
	}

	a.mask(findings)
	if a.output == "json" {
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		if findings == nil {
			findings = []status.Finding{}
		}
		if err := enc.Encode(findings); err != nil {
			return err
		}
	} else {
		a.printFindings(findings, scope, len(skipped) > 0)
	}
	for _, s := range skipped {
		fmt.Fprintln(a.err, a.pal.Dim("skipped "+s))
	}
	if len(findings) > 0 {
		return exitCodeError{code: exitProblems}
	}
	return nil
}

// partial means some kinds could not be read, so "healthy" covers only the rest.
func (a *app) printFindings(findings []status.Finding, scope string, partial bool) {
	if len(findings) == 0 {
		if partial {
			fmt.Fprintf(a.out, "%s No problems found in what could be read in %s; see the skipped kinds.\n", a.pal.Green("OK"), scope)
		} else {
			fmt.Fprintf(a.out, "%s Everything looks healthy in %s.\n", a.pal.Green("OK"), scope)
		}
		if !a.opts.AllNamespaces {
			// Only the current namespace (plus nodes) was checked; say so, because
			// a healthy answer here says nothing about the rest of the cluster.
			fmt.Fprintln(a.out, a.pal.Dim("Only this namespace and the nodes were checked. Whole cluster: kubekaze status -A"))
		}
		return
	}
	showNS := a.opts.AllNamespaces
	groups := map[string][]status.Finding{}
	var kinds []string
	for _, f := range findings {
		if _, ok := groups[f.Kind]; !ok {
			kinds = append(kinds, f.Kind)
		}
		groups[f.Kind] = append(groups[f.Kind], f)
	}
	order := map[string]int{"Node": 0, "Deployment": 1, "StatefulSet": 2, "DaemonSet": 3, "Pod": 4, "Job": 5, "PersistentVolumeClaim": 6, "HelmRelease": 7, "Namespace": -1}
	sort.SliceStable(kinds, func(i, j int) bool { return order[kinds[i]] < order[kinds[j]] })

	crit, warn := 0, 0
	for _, k := range kinds {
		fmt.Fprintln(a.out, a.pal.Bold(k+"s"))
		header := []string{"NAME", "STATUS", "DETAIL"}
		if showNS && k != "Node" {
			header = append([]string{"NAMESPACE"}, header...)
		}
		var rows [][]cell
		for _, f := range groups[k] {
			st := plain(f.Status)
			if f.Severity == status.Critical {
				st.style = a.pal.Red
				crit++
			} else {
				st.style = a.pal.Yellow
				warn++
			}
			r := []cell{plain(f.Name), st, plain(f.Detail)}
			if showNS && k != "Node" {
				r = append([]cell{plain(f.Namespace)}, r...)
			}
			rows = append(rows, r)
		}
		table(a.out, header, rows)
		fmt.Fprintln(a.out)
	}
	fmt.Fprintf(a.out, "%d critical, %d warning in %s. Next: kubekaze why <kind>/<name>\n", crit, warn, scope)
}
