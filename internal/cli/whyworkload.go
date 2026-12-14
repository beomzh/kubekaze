package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/beomzh/kubekaze/internal/events"
	"github.com/beomzh/kubekaze/internal/why"
)

var kindTitle = map[string]string{
	"deployment": "Deployment", "statefulset": "StatefulSet", "daemonset": "DaemonSet",
	"replicaset": "ReplicaSet", "job": "Job",
}

// podCounts is what a workload wants against what its controller has made.
type podCounts struct {
	meta    metav1.ObjectMeta
	wanted  int32
	updated int32    // pods of the current template
	total   int32    // pods of any template
	objects []string // "kind/name" whose FailedCreate events are about this
	failed  []string // messages of ReplicaFailure conditions
}

const workloadEvents = 3

// workloadProblem reports why a workload has fewer pods than it wants. Pod
// diagnosis cannot: a pod that was never created has no state to look at. It
// returns a nil report when no pod is missing. unhealthy is how many existing
// pods will be explained on their own.
func (a *app) workloadProblem(ctx context.Context, cs kubernetes.Interface, ns, kind, name string, pods []corev1.Pod, unhealthy int) (*whyReport, bool, error) {
	c, err := countPods(ctx, cs, ns, kind, name, pods)
	if err != nil {
		return nil, false, err
	}
	if c.wanted == 0 {
		return nil, true, nil
	}
	if c.updated >= c.wanted {
		return nil, false, nil
	}

	rows := failedCreates(ctx, cs, ns, c.objects)
	var causes []why.Cause
	seen := map[string]bool{}
	add := func(msg string) {
		if cause := why.CreateFailure(msg); !seen[cause.Title] {
			seen[cause.Title] = true
			causes = append(causes, cause)
		}
	}
	for i := len(rows) - 1; i >= 0; i-- { // newest first: its message is quoted
		add(rows[i].Message)
	}
	for _, msg := range c.failed {
		add(msg)
	}
	if len(causes) == 0 {
		// a rollout in progress has enough pods; unhealthy ones explain themselves
		if c.total >= c.wanted || unhealthy > 0 {
			return nil, false, nil
		}
		causes = []why.Cause{{Title: "Fewer pods exist than wanted, and nothing recorded says why", Score: 40,
			Evidence: []string{fmt.Sprintf("%d wanted, %d exist", c.wanted, c.total)},
			Hint:     "If it was changed a moment ago, run this again. Otherwise look at kubectl describe " + kind + "/" + name + " (events expire after about an hour) and at the controller manager."}}
	}
	// a blocked controller repeats one refusal per try: the last few are enough
	if len(rows) > workloadEvents {
		rows = rows[len(rows)-workloadEvents:]
	}
	return &whyReport{
		Namespace: ns, Workload: kind + "/" + name,
		Status:     fmt.Sprintf("%d/%d pods created", c.updated, c.wanted),
		Age:        events.Age(time.Since(c.meta.CreationTimestamp.Time)),
		Containers: []containerView{},
		Events:     rows,
		Causes:     causes,
	}, false, nil
}

func countPods(ctx context.Context, cs kubernetes.Interface, ns, kind, name string, pods []corev1.Pod) (podCounts, error) {
	var c podCounts
	self := kind + "/" + name
	one := func(p *int32) int32 {
		if p == nil {
			return 1
		}
		return *p
	}
	failure := func(err error) (podCounts, error) {
		return c, fmt.Errorf("getting %s %s/%s: %w", kind, ns, name, err)
	}
	switch kind {
	case "deployment":
		d, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return failure(err)
		}
		c = podCounts{meta: d.ObjectMeta, wanted: one(d.Spec.Replicas), updated: d.Status.UpdatedReplicas, total: d.Status.Replicas, objects: []string{self}}
		for _, cond := range d.Status.Conditions {
			if cond.Type == appsv1.DeploymentReplicaFailure && cond.Status == corev1.ConditionTrue {
				c.failed = append(c.failed, cond.Message)
			}
		}
		// pods are created by its ReplicaSets; only one still short of pods matters
		if sets, err := cs.AppsV1().ReplicaSets(ns).List(ctx, metav1.ListOptions{}); err == nil {
			for _, rs := range sets.Items {
				if o := metav1.GetControllerOf(&rs); o != nil && o.Kind == "Deployment" && o.Name == name && rs.Status.Replicas < one(rs.Spec.Replicas) {
					c.objects = append(c.objects, "replicaset/"+rs.Name)
				}
			}
		}
	case "replicaset":
		rs, err := cs.AppsV1().ReplicaSets(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return failure(err)
		}
		c = podCounts{meta: rs.ObjectMeta, wanted: one(rs.Spec.Replicas), updated: rs.Status.Replicas, total: rs.Status.Replicas, objects: []string{self}}
		for _, cond := range rs.Status.Conditions {
			if cond.Type == appsv1.ReplicaSetReplicaFailure && cond.Status == corev1.ConditionTrue {
				c.failed = append(c.failed, cond.Message)
			}
		}
	case "statefulset":
		s, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return failure(err)
		}
		c = podCounts{meta: s.ObjectMeta, wanted: one(s.Spec.Replicas), updated: s.Status.Replicas, total: s.Status.Replicas, objects: []string{self}}
	case "daemonset":
		d, err := cs.AppsV1().DaemonSets(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return failure(err)
		}
		c = podCounts{meta: d.ObjectMeta, wanted: d.Status.DesiredNumberScheduled, updated: d.Status.CurrentNumberScheduled, total: d.Status.CurrentNumberScheduled, objects: []string{self}}
	case "job":
		j, err := cs.BatchV1().Jobs(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return failure(err)
		}
		// a Job is short of pods only while it has never run one
		c = podCounts{meta: j.ObjectMeta, wanted: 1, objects: []string{self}}
		done := j.Status.Succeeded > 0 || j.Status.Failed > 0 || j.Spec.Suspend != nil && *j.Spec.Suspend
		for _, cond := range j.Status.Conditions {
			done = done || cond.Type == batchv1.JobComplete && cond.Status == corev1.ConditionTrue
		}
		if done || len(pods) > 0 {
			c.updated, c.total = 1, 1
		}
	default:
		return c, fmt.Errorf("unsupported kind %q", kind)
	}
	return c, nil
}

// failedCreates returns the FailedCreate events of the given "kind/name"
// objects, oldest first. Missing permission to read events is not an error:
// the workload's conditions still tell part of it.
func failedCreates(ctx context.Context, cs kubernetes.Interface, ns string, objects []string) []events.Row {
	var out []events.Row
	for _, obj := range objects {
		kind, name, _ := strings.Cut(obj, "/")
		rows, _, _, err := fetchEvents(ctx, cs, []string{ns}, "involvedObject.name="+name)
		if err != nil {
			return out
		}
		for _, r := range (events.Filter{Kind: kind, Name: name}).Apply(rows) {
			if r.Reason == "FailedCreate" {
				out = append(out, r)
			}
		}
	}
	events.Sort(out, "time", false)
	return out
}
