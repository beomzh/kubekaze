package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/beomzh/kubekaze/internal/events"
	"github.com/beomzh/kubekaze/internal/helm"
	"github.com/beomzh/kubekaze/internal/podstatus"
	"github.com/beomzh/kubekaze/internal/redact"
	"github.com/beomzh/kubekaze/internal/target"
	"github.com/beomzh/kubekaze/internal/term"
	"github.com/beomzh/kubekaze/internal/why"
)

type whyFlags struct {
	noRedact bool
	logLines int
	max      int
}

func (a *app) newWhyCmd() *cobra.Command {
	var f whyFlags
	cmd := &cobra.Command{
		Use:   "why [pods | pod | deploy/name | sts/name | ds/name | job/name | node/name | ns/name]",
		Short: "Explain why something is not working: timeline, evidence and suspected causes",
		Long: `Explain why a pod (or the unhealthy pods of a workload) is not working.

kubekaze gathers the pod's state, the last termination reason, its events,
the owner chain, recent rollouts and the tail of the failing container's log
(the previous run when it restarted), then ranks suspected causes with rules.
Common secrets in messages and log lines are masked unless --no-redact is given.

  kubekaze why api-7d9f
  kubekaze why deploy/api
  kubekaze why pod/api-7d9f -o json
  kubekaze why pod api-7d9f           same as pod/api-7d9f
  kubekaze why ns/payments            why a namespace stays Terminating
  kubekaze why pods                   mark the pods to explain in a list (unhealthy first)

For a workload that has fewer pods than it wants, kubekaze also says why they
are not created (quota, missing ServiceAccount, admission or security policy).`,
		Args: cobra.RangeArgs(0, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			args, err := joinKindArgs(args)
			if err != nil {
				return err
			}
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			return a.runWhy(cmd.Context(), ref, f)
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.noRedact, "no-redact", false, "do not mask secrets in messages and log lines")
	fl.IntVar(&f.logLines, "log-lines", 15, "number of log lines to include")
	fl.IntVar(&f.max, "max-pods", 3, "for a workload: how many unhealthy pods to explain")
	return cmd
}

type containerView struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Restarts int32  `json:"restarts"`
	Last     string `json:"lastTermination,omitempty"`
}

// helmView is the Helm release that manages the pod's workload.
type helmView struct {
	Release  string `json:"release"`
	Revision int    `json:"revision"`
	Status   string `json:"status"`
	Updated  string `json:"updated"`
}

type whyReport struct {
	Namespace  string          `json:"namespace"`
	Pod        string          `json:"pod,omitempty"`
	Workload   string          `json:"workload,omitempty"` // set instead of Pod
	Status     string          `json:"status"`
	Age        string          `json:"age"`
	Owners     []string        `json:"owners,omitempty"`
	Helm       *helmView       `json:"helm,omitempty"`
	Containers []containerView `json:"containers"`
	Events     []events.Row    `json:"events"`
	LogSource  string          `json:"logSource,omitempty"`
	Logs       []string        `json:"logs,omitempty"`
	Causes     []why.Cause     `json:"causes"`
	Healthy    bool            `json:"healthy"`
}

func (a *app) runWhy(ctx context.Context, ref string, f whyFlags) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	a.noRedact = f.noRedact
	ns, err := a.opts.ResolvedNamespace()
	if err != nil {
		return err
	}
	if isAllNodes(ref) {
		return a.whyAllNodes(ctx, cs)
	}
	if name, all, ok := nsRef(ref); ok {
		return a.whyNamespaces(ctx, cs, name, all)
	}
	var pods []corev1.Pod
	var reports []*whyReport // starts with the workload's own problem, if any
	if podsWord(ref) || ref == "" {
		// no target, or "pods": mark the pods to explain in a list, problems first
		picked, err := a.choosePods(ctx, cs, ns, true)
		if err != nil {
			return err
		}
		pods = picked
	} else {
		kind, name, err := target.ParseRef(ref)
		if err != nil {
			return err
		}
		if kind == "node" {
			return a.whyNode(ctx, cs, name)
		}
		if kind == "pod" {
			p, err := cs.CoreV1().Pods(ns).Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return fmt.Errorf("getting pod %s/%s: %w", ns, name, err)
			}
			pods = []corev1.Pod{*p}
		} else {
			sel, err := target.Selector(ctx, cs, ns, kind, name)
			if err != nil {
				return err
			}
			list, err := cs.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: sel})
			if err != nil {
				return fmt.Errorf("listing pods: %w", err)
			}
			for _, p := range list.Items {
				if !podstatus.Healthy(&p) || podstatus.Restarts(&p) > 0 {
					pods = append(pods, p)
				}
			}
			missing, scaledToZero, err := a.workloadProblem(ctx, cs, ns, kind, name, list.Items, len(pods))
			if err != nil {
				return err
			}
			if missing != nil {
				reports = append(reports, missing)
			}
			if len(pods) == 0 && missing == nil {
				if a.output == "json" {
					fmt.Fprintln(a.out, "[]")
					return nil
				}
				if scaledToZero && len(list.Items) == 0 {
					fmt.Fprintf(a.out, "%s %s/%s is scaled to 0: no pods are meant to run.\n", a.pal.Green("OK"), kind, name)
					return nil
				}
				fmt.Fprintf(a.out, "%s All %d pod(s) of %s/%s look healthy.\n", a.pal.Green("OK"), len(list.Items), kind, name)
				return nil
			}
			sort.SliceStable(pods, func(i, j int) bool {
				hi, hj := podstatus.Healthy(&pods[i]), podstatus.Healthy(&pods[j])
				if hi != hj {
					return !hi // unhealthy pods first
				}
				return podstatus.Restarts(&pods[i]) > podstatus.Restarts(&pods[j])
			})
			if len(pods) > f.max {
				fmt.Fprintf(a.err, "%s showing %d of %d unhealthy pods (--max-pods)\n", a.pal.Dim("note:"), f.max, len(pods))
				pods = pods[:f.max]
			}
		}

	}

	for i := range pods {
		r, err := a.buildWhy(ctx, cs, &pods[i], f)
		if err != nil {
			return err
		}
		reports = append(reports, r)
	}
	a.mask(reports)
	if a.output == "json" {
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		return enc.Encode(reports)
	}
	for i, r := range reports {
		if i > 0 {
			fmt.Fprintln(a.out)
		}
		a.printWhy(r)
	}
	for _, r := range reports {
		if !r.Healthy {
			return exitCodeError{code: exitProblems}
		}
	}
	return nil
}

func (a *app) buildWhy(ctx context.Context, cs kubernetes.Interface, pod *corev1.Pod, f whyFlags) (*whyReport, error) {
	now := time.Now()
	r := &whyReport{
		Namespace: pod.Namespace, Pod: pod.Name, Status: podstatus.Of(pod),
		Age: events.Age(now.Sub(pod.CreationTimestamp.Time)),
	}
	owners, rolloutAge := a.ownerChain(ctx, cs, pod, now)
	r.Owners = owners
	helmCause := a.helmOf(ctx, cs, pod, owners, r, now)

	for _, c := range pod.Status.ContainerStatuses {
		v := containerView{Name: c.Name, Restarts: c.RestartCount, State: describeState(c.State)}
		if t := c.LastTerminationState.Terminated; t != nil {
			v.Last = fmt.Sprintf("%s (exit %d)", orDash(t.Reason), t.ExitCode)
			if !t.FinishedAt.IsZero() {
				v.Last += " " + events.Age(now.Sub(t.FinishedAt.Time)) + " ago"
			}
		}
		r.Containers = append(r.Containers, v)
	}

	evRows, _, _, err := fetchEvents(ctx, cs, []string{pod.Namespace}, "involvedObject.name="+pod.Name)
	if err == nil {
		evRows = events.Filter{Kind: "pod", Name: pod.Name}.Apply(evRows)
		evRows = events.Collapse(evRows)
		events.Sort(evRows, "time", false)
		r.Events = evRows
	}

	var logContainer string
	var read []string
	r.LogSource, read, logContainer = a.failingLogs(ctx, cs, pod, f)
	r.Logs = lastLines(read, f.logLines) // shown; the diagnosis looks further back
	r.Causes = why.Diagnose(why.Evidence{Pod: pod, Events: r.Events, LogTail: read, LogContainer: logContainer, RolloutAge: rolloutAge, Now: now})
	// a failed release explains a broken pod only together with a real problem
	if helmCause != nil && len(r.Causes) > 0 {
		r.Causes = append(r.Causes, *helmCause)
	}
	r.Healthy = len(r.Causes) == 0
	return r, nil
}

// helmOf finds the Helm release that manages the pod's workload, from the
// annotations Helm puts on what it installs, and fills in r.Helm. It returns a
// cause when that release failed or is stuck.
func (a *app) helmOf(ctx context.Context, cs kubernetes.Interface, pod *corev1.Pod, owners []string, r *whyReport, now time.Time) *why.Cause {
	ann := pod.Annotations
	if len(owners) > 0 {
		kind, name, _ := strings.Cut(owners[len(owners)-1], "/")
		var top map[string]string
		switch kind {
		case "Deployment":
			if o, err := cs.AppsV1().Deployments(pod.Namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
				top = o.Annotations
			}
		case "StatefulSet":
			if o, err := cs.AppsV1().StatefulSets(pod.Namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
				top = o.Annotations
			}
		case "DaemonSet":
			if o, err := cs.AppsV1().DaemonSets(pod.Namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
				top = o.Annotations
			}
		case "Job":
			if o, err := cs.BatchV1().Jobs(pod.Namespace).Get(ctx, name, metav1.GetOptions{}); err == nil {
				top = o.Annotations
			}
		}
		if top["meta.helm.sh/release-name"] != "" {
			ann = top
		}
	}
	release, ns := ann["meta.helm.sh/release-name"], ann["meta.helm.sh/release-namespace"]
	if release == "" {
		return nil
	}
	if ns == "" {
		ns = pod.Namespace
	}
	rs, err := a.listHelm(ctx, ns, "name="+release)
	if err != nil {
		return nil
	}
	cur, ok := helm.Pick(rs, ns, release)
	if !ok {
		return nil
	}
	r.Helm = &helmView{Release: release, Revision: cur.Revision, Status: cur.Status, Updated: events.Age(now.Sub(cur.Updated))}
	for _, i := range helm.Issues(rs, now) {
		return &why.Cause{Title: fmt.Sprintf("The Helm release %q that manages this workload is %s", release, i.Release.Status), Score: 55,
			Evidence: []string{i.Detail},
			Hint:     "The cluster may not match what the chart intends. Look at `helm history " + release + " -n " + ns + "` and the failed upgrade's error, then fix and upgrade again or roll back."}
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func describeState(s corev1.ContainerState) string {
	switch {
	case s.Running != nil:
		return "Running"
	case s.Waiting != nil:
		return "Waiting: " + s.Waiting.Reason
	case s.Terminated != nil:
		return "Terminated: " + orDash(s.Terminated.Reason)
	}
	return "-"
}

// ownerChain follows controller owners and, for Deployments, reports how
// long ago the newest ReplicaSet was created.
func (a *app) ownerChain(ctx context.Context, cs kubernetes.Interface, pod *corev1.Pod, now time.Time) ([]string, time.Duration) {
	var chain []string
	var rollout time.Duration
	owner := metav1.GetControllerOf(pod)
	for depth := 0; owner != nil && depth < 4; depth++ {
		chain = append(chain, owner.Kind+"/"+owner.Name)
		switch owner.Kind {
		case "ReplicaSet":
			rs, err := cs.AppsV1().ReplicaSets(pod.Namespace).Get(ctx, owner.Name, metav1.GetOptions{})
			if err != nil {
				return chain, rollout
			}
			owner = metav1.GetControllerOf(rs)
			if owner != nil && owner.Kind == "Deployment" {
				if age, ok := a.newestRSAge(ctx, cs, pod.Namespace, owner.Name, now); ok {
					rollout = age
				}
			}
		case "Job":
			j, err := cs.BatchV1().Jobs(pod.Namespace).Get(ctx, owner.Name, metav1.GetOptions{})
			if err != nil {
				return chain, rollout
			}
			owner = metav1.GetControllerOf(j)
		default:
			return chain, rollout
		}
	}
	return chain, rollout
}

func (a *app) newestRSAge(ctx context.Context, cs kubernetes.Interface, ns, deploy string, now time.Time) (time.Duration, bool) {
	d, err := cs.AppsV1().Deployments(ns).Get(ctx, deploy, metav1.GetOptions{})
	if err != nil || d.Spec.Selector == nil {
		return 0, false
	}
	sel, err := metav1.LabelSelectorAsSelector(d.Spec.Selector)
	if err != nil {
		return 0, false
	}
	list, err := cs.AppsV1().ReplicaSets(ns).List(ctx, metav1.ListOptions{LabelSelector: sel.String()})
	if err != nil || len(list.Items) == 0 {
		return 0, false
	}
	newest := list.Items[0].CreationTimestamp.Time
	for _, rs := range list.Items {
		if rs.CreationTimestamp.Time.After(newest) {
			newest = rs.CreationTimestamp.Time
		}
	}
	return now.Sub(newest), true
}

// failingInit returns the init container that is holding the pod back, if any:
// the app containers have not run yet, so its log is the one that matters.
func failingInit(statuses []corev1.ContainerStatus) *corev1.ContainerStatus {
	for i := range statuses {
		c := &statuses[i]
		if t := c.State.Terminated; t != nil {
			if t.ExitCode != 0 {
				return c
			}
			continue
		}
		if c.RestartCount > 0 && !c.Ready {
			return c
		}
	}
	return nil
}

// failingContainer picks the container that is failing now: one that is not
// ready before one that is, then the one whose last run ended most recently.
// Taking the first restarted container reads the wrong log in multi-container
// pods.
func failingContainer(statuses []corev1.ContainerStatus) *corev1.ContainerStatus {
	ended := func(c *corev1.ContainerStatus) time.Time {
		if t := c.LastTerminationState.Terminated; t != nil {
			return t.FinishedAt.Time
		}
		return time.Time{}
	}
	var pick *corev1.ContainerStatus
	for i := range statuses {
		c := &statuses[i]
		if c.RestartCount == 0 && c.Ready {
			continue
		}
		if pick == nil || pick.Ready && !c.Ready || pick.Ready == c.Ready && ended(c).After(ended(pick)) {
			pick = c
		}
	}
	return pick
}

// scanLogLines is how much of a failing container's log the diagnosis reads.
const scanLogLines = 200

func lastLines(lines []string, n int) []string {
	if n >= 0 && len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}

// failingLogs returns the log tail of the container most likely to explain the
// problem: previous run if it restarted, else the current run.
func (a *app) failingLogs(ctx context.Context, cs kubernetes.Interface, pod *corev1.Pod, f whyFlags) (string, []string, string) {
	pick := failingInit(pod.Status.InitContainerStatuses)
	if pick == nil {
		pick = failingContainer(pod.Status.ContainerStatuses)
	}
	if pick == nil {
		return "", nil, ""
	}
	// the error is often well above the last lines, so read more than is shown
	lines := int64(f.logLines)
	if lines > 0 {
		lines = max(lines, scanLogLines)
	}
	try := func(previous bool) []string {
		req := cs.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, &corev1.PodLogOptions{Container: pick.Name, Previous: previous, TailLines: &lines})
		stream, err := req.Stream(ctx)
		if err != nil {
			return nil
		}
		defer stream.Close()
		var out []string
		sc := bufio.NewScanner(stream)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			l := sc.Text()
			if !f.noRedact {
				l = redact.Line(l)
			}
			out = append(out, l)
		}
		if len(out) == 1 && logUnavailable(out[0]) {
			return nil
		}
		return out
	}
	if pick.RestartCount > 0 {
		if l := try(true); len(l) > 0 {
			return fmt.Sprintf("previous run of container %q", pick.Name), l, pick.Name
		}
	}
	if l := try(false); len(l) > 0 {
		return fmt.Sprintf("current run of container %q", pick.Name), l, pick.Name
	}
	return "", nil, ""
}

func (a *app) printWhy(r *whyReport) {
	st := r.Status
	if r.Healthy {
		st = a.pal.Green(st)
	} else {
		st = a.pal.Red(st)
	}
	subject, name := "Pod", r.Pod
	if r.Workload != "" {
		kind, n, _ := strings.Cut(r.Workload, "/")
		subject, name = kindTitle[kind], n
	}
	fmt.Fprintf(a.out, "%s %s/%s   %s   age %s\n", a.pal.Bold(subject), term.SafeText(r.Namespace), term.SafeText(name), st, r.Age)
	if len(r.Owners) > 0 {
		fmt.Fprintf(a.out, "Owner: %s\n", term.SafeText(strings.Join(r.Owners, " -> ")))
	}
	if h := r.Helm; h != nil {
		fmt.Fprintf(a.out, "Helm release: %s (revision %d, %s, %s ago)\n", term.SafeText(h.Release), h.Revision, term.SafeText(h.Status), h.Updated)
	}

	if r.Workload == "" {
		fmt.Fprintln(a.out)
		fmt.Fprintln(a.out, a.pal.Bold("Containers"))
		rows := make([][]cell, 0, len(r.Containers))
		for _, c := range r.Containers {
			rows = append(rows, []cell{plain(c.Name), plain(c.State), plain(fmt.Sprint(c.Restarts)), plain(c.Last)})
		}
		table(a.out, []string{"NAME", "STATE", "RESTARTS", "LAST TERMINATION"}, rows)
	}

	if len(r.Events) > 0 {
		fmt.Fprintln(a.out)
		fmt.Fprintln(a.out, a.pal.Bold("Timeline (oldest first)"))
		show := r.Events
		if len(show) > 12 {
			show = show[len(show)-12:]
		}
		now := time.Now()
		var erows [][]cell
		for _, e := range show {
			erows = append(erows, a.eventCells(e, false, now))
		}
		table(a.out, []string{"LAST SEEN", "TYPE", "REASON", "OBJECT", "MESSAGE"}, erows)
	}

	if len(r.Logs) > 0 {
		fmt.Fprintln(a.out)
		fmt.Fprintf(a.out, "%s (%s)\n", a.pal.Bold("Last log lines"), term.SafeText(r.LogSource))
		for _, l := range r.Logs {
			fmt.Fprintln(a.out, "  "+term.SafeText(l))
		}
	}

	fmt.Fprintln(a.out)
	if r.Healthy {
		fmt.Fprintf(a.out, "%s No problem found for this pod.\n", a.pal.Green("OK"))
		return
	}
	fmt.Fprintln(a.out, a.pal.Bold("Suspected causes (most likely first)"))
	for i, c := range r.Causes {
		fmt.Fprintf(a.out, "%d. %s\n", i+1, a.pal.Yellow(term.SafeText(c.Title)))
		for _, e := range c.Evidence {
			fmt.Fprintf(a.out, "     - %s\n", term.SafeText(e))
		}
		if c.Hint != "" {
			fmt.Fprintf(a.out, "     %s %s\n", a.pal.Cyan("->"), term.SafeText(c.Hint))
		}
	}
}

// logUnavailable recognises the text the kubelet returns as a "log" when the
// container's log file is gone (rotated or garbage collected).
func logUnavailable(l string) bool {
	return strings.HasPrefix(l, "unable to retrieve container logs for ")
}
