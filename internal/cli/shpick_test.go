package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func pod(name string, phase corev1.PodPhase, deleting bool) corev1.Pod {
	p := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "d", CreationTimestamp: metav1.NewTime(time.Now().Add(-time.Hour))}, Status: corev1.PodStatus{Phase: phase}}
	if deleting {
		now := metav1.Now()
		p.DeletionTimestamp = &now
	}
	return p
}

func TestRunningPodChoicesOnlyOffersPodsYouCanEnter(t *testing.T) {
	names, labels := runningPodChoices([]corev1.Pod{
		pod("zeta", corev1.PodRunning, false), pod("alpha", corev1.PodRunning, false),
		pod("pending", corev1.PodPending, false), pod("done", corev1.PodSucceeded, false), pod("going", corev1.PodRunning, true),
	}, time.Now())
	if strings.Join(names, ",") != "alpha,zeta" || len(labels) != 2 || !strings.HasPrefix(labels[0], "alpha") {
		t.Errorf("names=%v labels=%v", names, labels)
	}
}

func TestShWithoutATargetNeedsATerminalOrAPod(t *testing.T) {
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: fake.NewSimpleClientset(), interactive: false}
	a.opts.Namespace = "d"
	err := a.runSh(context.Background(), "", nil, shFlags{})
	if err == nil || !strings.Contains(err.Error(), "pick a pod from a list") && !strings.Contains(err.Error(), "loading kubeconfig") {
		t.Errorf("err = %v", err)
	}
	empty := &app{out: &out, err: &errs, kc: fake.NewSimpleClientset(), interactive: true}
	empty.opts.Namespace = "d"
	if _, err := empty.pickRunningPod(context.Background(), empty.kc, "d"); err == nil || !strings.Contains(err.Error(), "no running pods in namespace d") {
		t.Errorf("empty namespace: %v", err)
	}
}
