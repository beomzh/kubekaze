package why

import (
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
)

func TestCreateFailureNamesTheRefusal(t *testing.T) {
	for msg, want := range map[string]string{
		`pods "x" is forbidden: exceeded quota: q`:                                          "ResourceQuota",
		`error looking up service account a/b: serviceaccount "b" not found`:                "ServiceAccount",
		`admission webhook "v.example.com" denied the request: no`:                          "webhook",
		`pods "x" is forbidden: violates PodSecurity "restricted:latest": ...`:              "security policy",
		`pods "x" is forbidden: unable to validate against any security context constraint`: "security policy",
		`pods "x" is forbidden: maximum cpu usage per Container is 1`:                       "LimitRange",
		`something else`: "cannot create pods",
	} {
		if got := CreateFailure(msg); !strings.Contains(got.Title, want) {
			t.Errorf("%q -> %q, want %q", msg, got.Title, want)
		}
	}
}

// An evicted pod can read ContainerStatusUnknown with no times recorded, and
// the Evicted event is gone after about an hour.
func TestEvictedPodIsExplainedFromItsReason(t *testing.T) {
	end := corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "ContainerStatusUnknown", ExitCode: 137}}
	p := &corev1.Pod{Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: "Evicted", Message: "low on ephemeral storage",
		ContainerStatuses: []corev1.ContainerStatus{{Name: "c", State: end, LastTerminationState: end}}}}
	got := Diagnose(Evidence{Pod: p, Now: time.Now()})
	if len(got) != 1 || got[0].Title != "The pod was evicted" {
		t.Fatalf("got %+v", got)
	}
	// the same eviction can also read as a plain Error with exit 137
	p.Status.ContainerStatuses[0].State.Terminated = &corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 137}
	p.Status.ContainerStatuses[0].LastTerminationState = corev1.ContainerState{}
	if got := Diagnose(Evidence{Pod: p, Now: time.Now()}); len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}
