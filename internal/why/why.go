// Package why turns the evidence about a pod into ranked, explainable
// suspected causes using deterministic rules (no AI).
package why

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/beomzh/kubekaze/internal/events"
	"github.com/beomzh/kubekaze/internal/podstatus"
)

// Cause is one suspected reason with the evidence that supports it.
type Cause struct {
	Title    string   `json:"title"`
	Score    int      `json:"score"`
	Evidence []string `json:"evidence"`
	Hint     string   `json:"hint,omitempty"`
	// Past marks something that happened and stopped: worth showing, but not a
	// current problem.
	Past bool `json:"past,omitempty"`
}

// Evidence is what Diagnose looks at.
type Evidence struct {
	Pod    *corev1.Pod
	Events []events.Row // events of this pod
	// LogTail is the last log lines of the failing container (already redacted).
	LogTail []string
	// LogContainer is the container LogTail was read from. Log lines are only
	// quoted as evidence for that container, never for another one.
	LogContainer string
	// RolloutAge, when non-zero, is how long ago the owning workload started
	// its newest rollout.
	RolloutAge time.Duration
	Now        time.Time
}

// Diagnose returns causes ordered by score (highest first). It returns nil
// when the pod looks healthy.
func Diagnose(ev Evidence) []Cause {
	p := ev.Pod
	if p == nil || podstatus.Healthy(p) && podstatus.Restarts(p) == 0 {
		return nil
	}
	var causes []Cause
	add := func(c Cause) { causes = append(causes, c) }

	// A lost leader lease explains the exit better than the exit code does.
	if c := leaderLost(ev); c != nil {
		add(*c)
	}

	// Terminated reasons and exit codes of init containers, current and last.
	for _, cs := range p.Status.InitContainerStatuses {
		for _, t := range terminations(cs) {
			if c := terminationCause(ev, causes, "Init container", cs.Name, t); c != nil {
				add(*c)
			}
		}
	}

	// Terminated reasons and exit codes, current and last.
	for _, cs := range p.Status.ContainerStatuses {
		for _, t := range terminations(cs) {
			if c := terminationCause(ev, causes, "Container", cs.Name, t); c != nil {
				add(*c)
			}
		}
		// a program that ends by itself in a pod that should keep running
		if t := cs.State.Terminated; t != nil && t.ExitCode == 0 && p.Status.Phase != corev1.PodSucceeded && p.Spec.RestartPolicy == corev1.RestartPolicyAlways {
			add(endsByItself(ev, cs.Name, "exit code 0, the pod is waiting to be started again"))
		}
		if w := cs.State.Waiting; w != nil {
			switch w.Reason {
			case "ImagePullBackOff", "ErrImagePull", "InvalidImageName":
				add(imagePull(cs.Image, w, ev.Events))
			case "CreateContainerConfigError", "CreateContainerError":
				if storageFailure(w.Message) {
					add(storageCause(w.Reason, w.Message))
					break
				}
				add(createContainer(w.Reason, w.Message))
			case "CrashLoopBackOff":
				if t := cs.LastTerminationState.Terminated; t != nil && t.ExitCode == 0 {
					add(endsByItself(ev, cs.Name, "last termination: exit code 0, then CrashLoopBackOff"))
					break
				}
				if !has(causes, "exits with an error", "OOMKilled", "SIGKILL", "leader lease") {
					add(Cause{Title: "The container keeps crashing (CrashLoopBackOff)", Score: 70,
						Evidence: append([]string{"waiting reason: CrashLoopBackOff"}, logsOf(ev, cs.Name)...),
						Hint:     "See the previous container's logs for the crash reason."})
				}
			}
		}
	}

	// Init containers
	for _, ic := range p.Status.InitContainerStatuses {
		// a crash loop already explained by its exit code needs no second entry
		if w := ic.State.Waiting; w != nil && w.Reason != "PodInitializing" && w.Reason != "" &&
			!(w.Reason == "CrashLoopBackOff" && has(causes, fmt.Sprintf("Init container %q ", ic.Name))) {
			add(Cause{Title: fmt.Sprintf("Init container %q is failing (%s)", ic.Name, w.Reason), Score: 85,
				Evidence: []string{oneLine(w.Message)}, Hint: "The pod will not start until its init containers succeed."})
		}
	}

	// Scheduling
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
			add(scheduling(c))
		}
	}

	// Events
	for _, r := range ev.Events {
		if r.Type != "Warning" {
			continue
		}
		switch r.Reason {
		case "Unhealthy":
			kind := "probe"
			if strings.Contains(r.Message, "Liveness") {
				kind = "liveness probe"
			} else if strings.Contains(r.Message, "Readiness") {
				kind = "readiness probe"
			}
			add(Cause{Title: "A " + kind + " is failing", Score: 75, Evidence: []string{evLine(r)},
				Hint: "Check the probe path/port/timeouts and whether the app is slow to start (consider a startupProbe)."})
		case "FailedMount", "FailedAttachVolume":
			add(Cause{Title: "A volume could not be mounted or attached", Score: 85, Evidence: []string{evLine(r)},
				Hint: "Check the PVC/PV status, the storage class, and that referenced Secrets/ConfigMaps exist."})
		case "Failed":
			if storageFailure(r.Message) && !has(causes, "container storage failed") {
				add(storageCause(r.Reason, r.Message))
			}
		case "Evicted", "Preempting":
			if p.Status.Reason == "Evicted" {
				continue // said once below, from the pod itself
			}
			add(Cause{Title: "The pod was evicted or preempted", Score: 80, Evidence: []string{evLine(r)}, Hint: "Look at node pressure (kubectl describe node) and pod priorities."})
		case "FailedCreate", "FailedCreatePodSandBox":
			add(Cause{Title: "The pod sandbox/network could not be created", Score: 80, Evidence: []string{evLine(r)}, Hint: "Often a CNI or runtime problem on the node."})
		}
	}
	// The status column can read ContainerStatusUnknown for an evicted pod, and
	// the event expires, so go by the pod's own reason.
	if p.Status.Reason == "Evicted" {
		add(Cause{Title: "The pod was evicted", Score: 90, Evidence: []string{"pod reason: " + p.Status.Reason + ": " + p.Status.Message},
			Hint: "Evicted pods are not restarted. Fix node pressure; delete leftovers with: kubekaze rm pods --status Evicted"})
	}
	if p.DeletionTimestamp != nil && ev.Now.Sub(p.DeletionTimestamp.Time) > time.Minute {
		add(Cause{Title: "The pod is stuck terminating", Score: 85,
			Evidence: []string{fmt.Sprintf("deletion requested %s ago", events.Age(ev.Now.Sub(p.DeletionTimestamp.Time))), fmt.Sprintf("finalizers: %v", p.Finalizers)},
			Hint:     "Look for finalizers, an unresponsive node, or a process that ignores SIGTERM."})
	}

	// Context: a recent rollout often explains the change.
	if ev.RolloutAge > 0 && ev.RolloutAge < 30*time.Minute && len(causes) > 0 {
		add(Cause{Title: "A rollout started recently", Score: 40,
			Evidence: []string{fmt.Sprintf("newest ReplicaSet created %s ago", events.Age(ev.RolloutAge))},
			Hint:     "The problem may come from the new version. Compare with the previous revision: kubectl rollout history."})
	}

	sort.SliceStable(causes, func(i, j int) bool { return causes[i].Score > causes[j].Score })
	return dedupe(causes)
}

func dedupe(cs []Cause) []Cause {
	seen := map[string]bool{}
	out := cs[:0]
	for _, c := range cs {
		if seen[c.Title] {
			continue
		}
		seen[c.Title] = true
		out = append(out, c)
	}
	return out
}

func has(cs []Cause, subs ...string) bool {
	for _, c := range cs {
		for _, s := range subs {
			if strings.Contains(c.Title, s) {
				return true
			}
		}
	}
	return false
}

func imagePull(image string, w *corev1.ContainerStateWaiting, evs []events.Row) Cause {
	msg := w.Message
	for _, r := range evs {
		if r.Reason == "Failed" && strings.Contains(r.Message, "image") {
			msg = r.Message
		}
	}
	hint := "Check the image name and tag, and that the registry is reachable."
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "not found") || strings.Contains(low, "manifest unknown"):
		hint = "The image or tag does not exist. Check for a typo in the name/tag."
	case strings.Contains(low, "unauthorized") || strings.Contains(low, "denied") || strings.Contains(low, "authentication"):
		hint = "The registry rejected the credentials. Check imagePullSecrets in the pod/ServiceAccount."
	case strings.Contains(low, "timeout") || strings.Contains(low, "no such host") || strings.Contains(low, "connection refused"):
		hint = "The node cannot reach the registry. Check DNS, proxy and network policy."
	case strings.Contains(low, "toomanyrequests") || strings.Contains(low, "rate limit"):
		hint = "The registry is rate limiting pulls. Use a mirror or authenticate."
	}
	return Cause{Title: fmt.Sprintf("The image %q cannot be pulled", image), Score: 95, Evidence: []string{w.Reason + ": " + oneLine(msg)}, Hint: hint}
}

var insufficient = regexp.MustCompile(`Insufficient ([a-z0-9./-]+)`)

func scheduling(c corev1.PodCondition) Cause {
	msg := c.Message
	cause := Cause{Title: "The pod cannot be scheduled onto any node", Score: 90, Evidence: []string{c.Reason + ": " + oneLine(msg)}}
	switch {
	case insufficient.MatchString(msg):
		res := strings.TrimRight(insufficient.FindStringSubmatch(msg)[1], ".")
		cause.Title = "No node has enough " + res + " for this pod"
		cause.Hint = "Lower the pod's " + res + " request, add nodes, or free capacity."
	case strings.Contains(msg, "untolerated taint"):
		cause.Title = "Every node has a taint the pod does not tolerate"
		cause.Hint = "Add a matching toleration, or use nodes without that taint."
	case strings.Contains(msg, "node affinity") || strings.Contains(msg, "node selector"):
		cause.Title = "No node matches the pod's nodeSelector / affinity"
		cause.Hint = "Check nodeSelector and affinity against the node labels."
	case strings.Contains(msg, "unbound") || strings.Contains(msg, "PersistentVolumeClaim"):
		cause.Title = "The pod waits for a PersistentVolumeClaim that is not bound"
		cause.Hint = "Check the PVC and its StorageClass (kubectl get pvc)."
	}
	return cause
}

func memoryLimit(p *corev1.Pod, container string) string {
	for _, c := range p.Spec.Containers {
		if c.Name == container {
			if q, ok := c.Resources.Limits[corev1.ResourceMemory]; ok {
				return q.String()
			}
			return "none set"
		}
	}
	return "unknown"
}

func evLine(r events.Row) string {
	s := fmt.Sprintf("%s: %s", r.Reason, oneLine(r.Message))
	if r.Count > 1 {
		s += fmt.Sprintf(" (x%d)", r.Count)
	}
	return s
}

// maxEvidence caps one line of evidence. Runtime errors can be over a thousand
// characters (full mount options and layer paths) and bury the actual cause.
const maxEvidence = 240

func oneLine(s string) string {
	return Shorten(strings.Join(strings.Fields(s), " "), maxEvidence)
}

// Shorten cuts s to at most n characters, keeping the start and marking the cut.
func Shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// logsOf returns the last log lines as evidence for the container they were
// read from, and nothing for any other container.
func logsOf(ev Evidence, container string) []string {
	if ev.LogContainer != "" && ev.LogContainer != container {
		return nil
	}
	return errorLines(ev.LogTail, 3)
}

// errorLine matches lines that say what went wrong: klog error and fatal
// prefixes, common level fields and failure words.
var errorLine = regexp.MustCompile(`(?i)(^[EF]\d{4} |\bpanic\b|\bfatal\b|\berror\b|\bexception\b|\bfail(ed|ure)?\b|traceback|denied|refused|forbidden|no such|not found|timed? ?out)`)

// errorLines picks the last n lines that report a problem, in their original
// order; when none does, the last n lines. Long lines are cut.
func errorLines(lines []string, n int) []string {
	var hit []string
	for _, l := range lines {
		if errorLine.MatchString(l) {
			hit = append(hit, l)
		}
	}
	if len(hit) == 0 {
		hit = lines
	}
	var out []string
	for _, l := range tail(hit, n) {
		out = append(out, Shorten(l, maxEvidence))
	}
	return out
}

func endsByItself(ev Evidence, container, what string) Cause {
	return Cause{Title: fmt.Sprintf("Container %q finishes successfully and is started again (exit code 0)", container), Score: 72,
		Evidence: append([]string{what}, logsOf(ev, container)...),
		Hint:     "The program ends on its own, so Kubernetes restarts it. A Deployment needs a process that keeps running: check the command and args, or use a Job for one-off work."}
}

// terminations are the current and the previous end of a container.
func terminations(cs corev1.ContainerStatus) []*corev1.ContainerStateTerminated {
	var out []*corev1.ContainerStateTerminated
	for _, t := range []*corev1.ContainerStateTerminated{cs.State.Terminated, cs.LastTerminationState.Terminated} {
		if t != nil {
			out = append(out, t)
		}
	}
	return out
}

// terminationCause explains why one run of a container ended, or returns nil
// for a normal end. kind is "Container" or "Init container".
func terminationCause(ev Evidence, found []Cause, kind, name string, t *corev1.ContainerStateTerminated) *Cause {
	label := fmt.Sprintf("%s %q", kind, name)
	switch {
	case ev.Pod.Status.Reason == "Evicted" && t.Reason != "OOMKilled" && (t.ExitCode == 137 || t.Reason == "ContainerStatusUnknown"):
		// the kubelet removed the container while evicting: the eviction is the cause
		return nil
	case t.Reason == "OOMKilled":
		return &Cause{
			Title:    label + " was killed for exceeding its memory limit",
			Score:    95,
			Evidence: []string{fmt.Sprintf("last termination: OOMKilled (exit code %d)%s", t.ExitCode, endedAt(t)), "memory limit: " + memoryLimit(ev.Pod, name)},
			Hint:     "Raise the memory limit, or look for a memory leak. Compare with real usage: kubectl top pod.",
		}
	case t.ExitCode == 137:
		return &Cause{
			Title:    label + " was killed with SIGKILL (exit 137)",
			Score:    60,
			Evidence: []string{"exit code 137 without an OOMKilled reason"},
			Hint:     "Often a failing liveness probe, node memory pressure, or a manual kill. Check the probe events above.",
		}
	case t.ExitCode != 0 && t.Reason != "Completed" && !(name == ev.LogContainer && has(found, "leader lease")):
		meaning, hint := exitMeaning(t.ExitCode, t.Reason)
		title := fmt.Sprintf("%s exits with an error (exit code %d)", label, t.ExitCode)
		if meaning != "" {
			title += ": " + meaning
		}
		evidence := []string{fmt.Sprintf("termination reason: %s, exit code %d", orDash(t.Reason), t.ExitCode)}
		if t.Message != "" {
			evidence = append(evidence, oneLine(t.Message))
		}
		return &Cause{Title: title, Score: 80, Evidence: append(evidence, logsOf(ev, name)...), Hint: hint}
	}
	return nil
}

// exitMeaning says what an exit code usually means. These are conventions of
// shells, signals (128+n) and container runtimes, not guarantees.
func exitMeaning(code int32, reason string) (meaning, hint string) {
	const readLogs = "Read the log lines above (kubekaze logs <pod> includes the previous run)."
	switch code {
	case 126:
		return "the command could not be executed", "Usually permissions or a wrong file type: check the image, command and args, and the securityContext. This is not the application failing."
	case 127:
		return "the command was not found", "Check command and args against what the image contains (path, spelling, missing shell). This is not the application failing."
	case 128:
		return "the container could not be started", "The runtime could not start the process: check command, args, working directory and mounts."
	case 134:
		return "the program aborted (SIGABRT)", "An assertion or a runtime library stopped it. " + readLogs
	case 139:
		return "segmentation fault (SIGSEGV)", "A crash inside the program or a library, or an image built for another CPU. " + readLogs
	case 143:
		return "stopped by SIGTERM", "Something asked it to stop: a rollout, eviction, a failing liveness probe or a drain. Check the events."
	case 255:
		if reason == "Unknown" {
			return "the runtime lost track of it", "Common after a node reboot or a runtime restart. Check the node: kubekaze why node/<name>."
		}
	}
	return "", "The application fails on its own. " + readLogs
}

// leaderLost recognises a program that stopped because it could not renew its
// leader lease, from the log of the container it was read from.
func leaderLost(ev Evidence) *Cause {
	if ev.LogContainer == "" {
		return nil
	}
	lost, unreachable := false, false
	var quoted []string
	for _, line := range ev.LogTail {
		low := strings.ToLower(line)
		isLost := strings.Contains(low, "leaderelection lost") || strings.Contains(low, "leader election lost") ||
			strings.Contains(low, "failed to renew lease") || strings.Contains(low, "lost leader lease")
		isLease := isLost || strings.Contains(low, "resource lock") || strings.Contains(low, "/leases/")
		if !isLease {
			continue
		}
		lost = lost || isLost
		if strings.Contains(low, "deadline exceeded") || strings.Contains(low, "timeout") || strings.Contains(low, "timed out") ||
			strings.Contains(low, "connection refused") || strings.Contains(low, "unexpected eof") {
			unreachable = true
		}
		quoted = append(quoted, Shorten(line, maxEvidence))
	}
	if !lost {
		return nil
	}
	title := fmt.Sprintf("Container %q stopped because it lost its leader lease", ev.LogContainer)
	if unreachable {
		title += ": the API server did not answer in time"
	}
	return &Cause{
		Title:    title,
		Score:    88,
		Evidence: tail(quoted, 3),
		Hint:     "The program exits on purpose when it cannot renew its lease, so the problem is usually not in this pod. Check the API server and etcd (slow disk, \"took too long\", leader changes) and the network to the API endpoint. Failing probes here are likely a consequence.",
	}
}

// storageFailure reports whether a container-runtime error says the node's
// container storage failed, as opposed to a pod configuration mistake.
func storageFailure(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "input/output error") ||
		(strings.Contains(m, "overlay") && strings.Contains(m, "failed to mount container")) ||
		strings.Contains(m, "read-only file system") ||
		strings.Contains(m, "no space left on device")
}

func storageCause(reason, msg string) Cause {
	return Cause{
		Title:    "The node's container storage failed (I/O error), not the pod's configuration",
		Score:    96,
		Evidence: []string{reason + ": " + oneLine(msg)},
		Hint:     "The runtime could not mount the container's filesystem on this node. Check the node disk and filesystem (dmesg, journalctl -u crio, df -h /var/lib/containers); other pods on the node may fail the same way. A restart of CRI-O or a drain and reboot of the node usually clears it once the disk is healthy.",
	}
}

// createContainer reads the kubelet's message: a refused security setting, a
// missing ConfigMap or Secret, or something else that the message itself names.
func createContainer(reason, msg string) Cause {
	c := Cause{Score: 90, Evidence: []string{reason + ": " + oneLine(msg)}}
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "non-numeric user"):
		c.Title = "runAsNonRoot is set, but the image's user is a name, so it cannot be verified as non-root"
		c.Hint = "Set securityContext.runAsUser to that user's numeric UID (not 0), or use an image whose USER is numeric."
	case strings.Contains(m, "will run as root"), strings.Contains(m, "non-root policy"):
		c.Title = "runAsNonRoot is set, but the container would run as root"
		c.Hint = "Set securityContext.runAsUser to a non-zero UID, or use an image that does not run as root."
	case strings.Contains(m, "secret"), strings.Contains(m, "configmap"):
		c.Title = "The container could not be created: a ConfigMap/Secret or key it needs is not available"
		c.Hint = "Check that every referenced ConfigMap/Secret and key exists in this namespace."
	default:
		c.Title = "The container could not be created"
		c.Hint = "The message above says what the kubelet or the container runtime refused."
	}
	return c
}

// endedAt is " at <time>", or nothing when the kubelet did not record one.
func endedAt(t *corev1.ContainerStateTerminated) string {
	if t.FinishedAt.IsZero() {
		return ""
	}
	return " at " + t.FinishedAt.Format(time.RFC3339)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func tail(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	return lines[len(lines)-n:]
}
