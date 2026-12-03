package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/beomzh/kubekaze/internal/podstatus"
	"github.com/beomzh/kubekaze/internal/ui"
)

// podsWord reports whether ref asks for the pod list ("pods"), as in "rm pods".
func podsWord(ref string) bool { return strings.EqualFold(ref, "pods") }

// orderForChoice sorts pods for the picker: with problemsFirst the unhealthy
// ones (then those that restarted) come first, otherwise by name.
func orderForChoice(pods []corev1.Pod, problemsFirst bool) {
	sort.SliceStable(pods, func(i, j int) bool {
		if problemsFirst {
			hi, hj := podstatus.Healthy(&pods[i]), podstatus.Healthy(&pods[j])
			if hi != hj {
				return !hi
			}
			if ri, rj := podstatus.Restarts(&pods[i]), podstatus.Restarts(&pods[j]); ri != rj {
				return ri > rj
			}
		}
		return pods[i].Name < pods[j].Name
	})
}

// choosePods lets the user mark one or more pods of ns in a list. It needs a
// terminal; scripts must name their target.
func (a *app) choosePods(ctx context.Context, cs kubernetes.Interface, ns string, problemsFirst bool) ([]corev1.Pod, error) {
	if !a.interactive {
		return nil, fmt.Errorf("give a pod, workload (deploy/x) or -l selector; in a terminal, \"pods\" lets you pick from a list")
	}
	list, err := cs.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing pods in %s: %w", ns, err)
	}
	if len(list.Items) == 0 {
		return nil, fmt.Errorf("no pods in namespace %s (another one: -n <namespace>)", ns)
	}
	orderForChoice(list.Items, problemsFirst)
	chosen, err := a.pickPods(list.Items, false)
	if err != nil {
		return nil, err
	}
	if len(chosen) == 0 {
		return nil, ui.ErrCancelled
	}
	return chosen, nil
}
