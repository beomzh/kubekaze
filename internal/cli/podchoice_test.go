package cli

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestOrderForChoiceProblemsFirstThenName(t *testing.T) {
	ok := func(name string) corev1.Pod {
		return corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.PodStatus{Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{Name: "c", Ready: true, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	}
	bad := func(name string, restarts int32) corev1.Pod {
		return corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.PodStatus{Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{Name: "c", RestartCount: restarts, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}}}
	}
	pods := []corev1.Pod{ok("b"), bad("loop-few", 2), ok("a"), bad("loop-many", 9)}
	orderForChoice(pods, true)
	got := []string{pods[0].Name, pods[1].Name, pods[2].Name, pods[3].Name}
	if strings.Join(got, ",") != "loop-many,loop-few,a,b" {
		t.Errorf("problems first: %v", got)
	}
	orderForChoice(pods, false)
	if pods[0].Name != "a" || pods[3].Name != "loop-many" {
		t.Errorf("by name: %v", pods)
	}
}

func TestPodsWordAndNoTargetNeedATerminal(t *testing.T) {
	if !podsWord("pods") || podsWord("pod") || podsWord("api") {
		t.Error("podsWord")
	}
	cs := fake.NewSimpleClientset(&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "d"}})
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: cs}
	a.opts.Namespace = "d"
	for name, run := range map[string]func() error{
		"why":      func() error { return a.runWhy(context.Background(), "", whyFlags{max: 3, logLines: 5}) },
		"why pods": func() error { return a.runWhy(context.Background(), "pods", whyFlags{max: 3, logLines: 5}) },
		"logs":     func() error { return a.runLogs(context.Background(), "pods", logsFlags{tail: -1}) },
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "pods\" lets you pick") {
			t.Errorf("%s without a terminal: %v", name, err)
		}
	}
	empty := &app{out: &out, err: &errs, kc: fake.NewSimpleClientset(), interactive: true}
	empty.opts.Namespace = "d"
	if _, err := empty.choosePods(context.Background(), empty.kc, "d", true); err == nil || !strings.Contains(err.Error(), "no pods in namespace d") {
		t.Errorf("empty namespace: %v", err)
	}
}
