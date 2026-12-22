package cli

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestMessagesAreMaskedInTextAndJSON(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "shop"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app",
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CreateContainerError", Message: "DB_PASS=hunter2 rejected"}}}}},
	}
	ev := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "e", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "api", Namespace: "shop"},
		Type:           "Warning", Reason: "Unhealthy", Message: "Readiness probe failed: redis://:hunter2@cache:6379",
	}
	cs := fake.NewSimpleClientset(pod, ev)
	for _, output := range []string{"text", "json"} {
		for _, noRedact := range []bool{false, true} {
			var out, errs strings.Builder
			a := &app{out: &out, err: &errs, kc: cs, output: output}
			a.opts.Namespace = "shop"
			_ = a.runWhy(context.Background(), "pod/api", whyFlags{noRedact: noRedact, max: 3})
			if !strings.Contains(out.String(), "probe failed") {
				t.Fatalf("%s: event missing: %s %s", output, out.String(), errs.String())
			}
			if got := strings.Contains(out.String(), "hunter2"); got != noRedact {
				t.Errorf("why %s --no-redact=%v: secret shown=%v\n%s", output, noRedact, got, out.String())
			}
		}
	}
}
