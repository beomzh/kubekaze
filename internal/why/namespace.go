package why

import (
	"fmt"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/beomzh/kubekaze/internal/events"
)

// NsObject is something still inside a namespace that is being deleted.
type NsObject struct {
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Deleting   bool      `json:"deleting"` // deletionTimestamp is set
	Finalizers []string  `json:"finalizers,omitempty"`
	Since      time.Time `json:"deletingSince,omitempty"`
}

// NamespaceEvidence is what DiagnoseNamespace looks at.
type NamespaceEvidence struct {
	Namespace *corev1.Namespace
	// Remaining are the objects still in the namespace (metadata only).
	Remaining []NsObject
	// Unavailable are API groups the server could not list, e.g. "metrics.k8s.io/v1beta1".
	Unavailable []string
	// APIServices describe the unavailable ones when they could be read.
	APIServices []APIServiceInfo
	Now         time.Time
}

// APIServiceInfo is an aggregated API that does not answer.
type APIServiceInfo struct {
	Name    string `json:"name"`
	Service string `json:"service,omitempty"` // namespace/name
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// namespaceGrace is how long a deletion may take before it is a problem.
const namespaceGrace = 2 * time.Minute

// Terminating reports whether the namespace is being deleted, and since when.
func Terminating(ns *corev1.Namespace) (time.Time, bool) {
	if ns == nil || ns.DeletionTimestamp == nil {
		return time.Time{}, false
	}
	return ns.DeletionTimestamp.Time, true
}

// DiagnoseNamespace returns the reasons a namespace does not finish
// terminating, most likely first. It returns nil for a namespace that is not
// being deleted or was only just asked to.
func DiagnoseNamespace(ev NamespaceEvidence) []Cause {
	since, ok := Terminating(ev.Namespace)
	if !ok || ev.Now.Sub(since) < namespaceGrace {
		return nil
	}
	var causes []Cause
	cond := func(t string) *corev1.NamespaceCondition {
		for i := range ev.Namespace.Status.Conditions {
			if c := &ev.Namespace.Status.Conditions[i]; string(c.Type) == t && c.Status == corev1.ConditionTrue {
				return c
			}
		}
		return nil
	}

	// 1. The namespace controller cannot even list some resource types.
	discovery := cond("NamespaceDeletionDiscoveryFailure")
	if len(ev.Unavailable) > 0 || discovery != nil {
		evidence := []string{}
		if len(ev.Unavailable) > 0 {
			evidence = append(evidence, "API group(s) not answering: "+strings.Join(ev.Unavailable, ", "))
		}
		hint := "A broken aggregated API (APIService) blocks every namespace deletion. Find it with `kubectl get apiservice | grep -v True`, then repair or restart what serves it (often metrics-server or an operator's API), or delete the APIService if its provider was uninstalled."
		for _, s := range ev.APIServices {
			line := "apiservice " + s.Name
			if s.Service != "" {
				line += " -> service " + s.Service
			}
			if s.Reason != "" {
				line += ": " + s.Reason
			}
			evidence = append(evidence, line)
			if s.Reason == "ServiceNotFound" {
				hint = "The service behind this APIService no longer exists, so its provider is gone: delete the APIService (`kubectl delete apiservice " + s.Name + "`) and the stuck namespaces finish by themselves."
				if ns, _, ok := strings.Cut(s.Service, "/"); ok && ns == ev.Namespace.Name {
					hint += " This namespace held that service itself and is waiting for it."
				}
			}
		}
		if discovery != nil {
			evidence = append(evidence, oneLine(discovery.Message))
		}
		causes = append(causes, Cause{
			Title:    "Some API groups do not answer, so the namespace controller cannot finish deleting",
			Score:    95,
			Evidence: evidence,
			Hint:     hint,
		})
	}

	// 2. Objects waiting for a finalizer that nobody removes.
	byKind := map[string][]NsObject{}
	var kinds []string
	for _, o := range ev.Remaining {
		if o.Deleting && len(o.Finalizers) > 0 {
			if _, seen := byKind[o.Kind]; !seen {
				kinds = append(kinds, o.Kind)
			}
			byKind[o.Kind] = append(byKind[o.Kind], o)
		}
	}
	sort.Strings(kinds)
	if len(kinds) > 0 {
		total, evidence := 0, []string{}
		for _, k := range kinds {
			total += len(byKind[k])
			for i, o := range byKind[k] {
				if len(evidence) >= 8 {
					break
				}
				if i == 3 {
					evidence = append(evidence, fmt.Sprintf("%s: and %d more", k, len(byKind[k])-3))
					break
				}
				evidence = append(evidence, fmt.Sprintf("%s/%s waits for %s (deleting for %s)", strings.ToLower(k), o.Name, strings.Join(o.Finalizers, ", "), events.Age(ev.Now.Sub(o.Since))))
			}
		}
		causes = append(causes, Cause{
			Title:    fmt.Sprintf("%d object(s) are waiting for a finalizer that is not being removed", total),
			Score:    92,
			Evidence: evidence,
			Hint:     "A finalizer is removed by the controller that added it. Check that this controller (usually an operator or a CRD's controller) is running; if it was uninstalled, reinstall it so it can clean up. Only as a last resort remove the finalizer yourself (`kubectl patch <kind> <name> -n " + ev.Namespace.Name + ` --type merge -p '{"metadata":{"finalizers":null}}'` + "), after making sure nothing outside the cluster still needs cleaning up.",
		})
	}

	// 3. Deleting a resource type failed (admission webhook, RBAC, ...).
	if c := cond("NamespaceDeletionContentFailure"); c != nil {
		causes = append(causes, Cause{
			Title:    "Deleting the contents of the namespace failed",
			Score:    88,
			Evidence: []string{oneLine(c.Message)},
			Hint:     "Often a validating webhook that rejects deletes or is unreachable (check `kubectl get validatingwebhookconfiguration`), or missing permissions for the namespace controller.",
		})
	}

	// 4. Things still there that nothing is deleting.
	var stuckPods, others int
	counts := map[string]int{}
	for _, o := range ev.Remaining {
		if o.Deleting && len(o.Finalizers) > 0 {
			continue
		}
		if o.Kind == "Pod" && o.Deleting {
			stuckPods++
			continue
		}
		counts[o.Kind]++
		others++
	}
	if stuckPods > 0 {
		causes = append(causes, Cause{
			Title:    fmt.Sprintf("%d pod(s) are stuck terminating", stuckPods),
			Score:    80,
			Evidence: []string{"pods being deleted without finalizers: the node that runs them is usually down or its kubelet does not answer"},
			Hint:     "Check the nodes: kubekaze why nodes. Pods on a dead node stay Terminating until the node returns or is removed.",
		})
	}
	if others > 0 && len(causes) == 0 {
		var parts []string
		for k, n := range counts {
			parts = append(parts, fmt.Sprintf("%d %s", n, k))
		}
		sort.Strings(parts)
		causes = append(causes, Cause{
			Title:    "The namespace still holds objects that are not being deleted",
			Score:    60,
			Evidence: []string{strings.Join(parts, ", ")},
			Hint:     "The namespace controller retries on its own and the conditions above say what it last tried. If this stays, check the controller manager logs.",
		})
	}

	// 5. Nothing left inside; only the namespace's own finalizer holds it.
	if len(causes) == 0 && len(ev.Remaining) == 0 && len(ev.Namespace.Spec.Finalizers) > 0 {
		fin := make([]string, len(ev.Namespace.Spec.Finalizers))
		for i, f := range ev.Namespace.Spec.Finalizers {
			fin[i] = string(f)
		}
		causes = append(causes, Cause{
			Title:    "The namespace is empty but its own finalizer is still set",
			Score:    50,
			Evidence: []string{"spec.finalizers: " + strings.Join(fin, ", ")},
			Hint:     "The namespace controller removes it once it has verified the namespace is empty. If a controller manager is not running or is failing, check its logs.",
		})
	}

	sort.SliceStable(causes, func(i, j int) bool { return causes[i].Score > causes[j].Score })
	return causes
}
