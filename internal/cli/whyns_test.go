package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/beomzh/kubekaze/internal/why"
)

func stuckNamespace(name string, ago time.Duration) *corev1.Namespace {
	t := metav1.NewTime(time.Now().Add(-ago))
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, DeletionTimestamp: &t, Finalizers: []string{"kubernetes"}},
		Status: corev1.NamespaceStatus{Phase: corev1.NamespaceTerminating}}
}

func TestNsRef(t *testing.T) {
	for ref, want := range map[string][3]any{
		"ns": {"", true, true}, "namespaces": {"", true, true}, "ns/app": {"app", false, true},
		"namespace/app": {"app", false, true}, "project/app": {"app", false, true},
		"deploy/app": {"", false, false}, "pod-name": {"", false, false}, "ns/": {"", false, false},
	} {
		n, all, ok := nsRef(ref)
		if n != want[0] || all != want[1] || ok != want[2] {
			t.Errorf("nsRef(%q) = %q %v %v", ref, n, all, ok)
		}
	}
}

func TestWhyNamespaceExplainsWhatBlocksTheDeletion(t *testing.T) {
	cs := fake.NewSimpleClientset(stuckNamespace("old", 72*time.Hour), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "fine"}})
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: cs, nsFn: func(context.Context, string) (nsContent, error) {
		return nsContent{
			Remaining:   []why.NsObject{{Kind: "Widget", Name: "w1", Deleting: true, Finalizers: []string{"example.com/cleanup"}, Since: time.Now().Add(-70 * time.Hour)}, {Kind: "ConfigMap", Name: "c"}},
			Unavailable: []string{"metrics.k8s.io/v1beta1"},
		}, nil
	}}
	err := a.whyNamespaces(context.Background(), cs, "old", false)
	o := out.String()
	if _, ok := err.(exitCodeError); !ok {
		t.Errorf("a stuck namespace exits 3, got %v", err)
	}
	for _, want := range []string{"Terminating", "deleting for 3d", "Widget", "metrics.k8s.io/v1beta1", "widget/w1 waits for example.com/cleanup"} {
		if !strings.Contains(o, want) {
			t.Errorf("missing %q in\n%s", want, o)
		}
	}
	out.Reset()
	if err := a.whyNamespaces(context.Background(), cs, "", true); err == nil || !strings.Contains(out.String(), "old") || strings.Contains(out.String(), "fine") {
		t.Errorf("why ns lists only terminating ones: err=%v\n%s", err, out.String())
	}
}

func TestStatusReportsTerminatingNamespaces(t *testing.T) {
	cs := fake.NewSimpleClientset(stuckNamespace("old", 5*24*time.Hour), stuckNamespace("fresh", 20*time.Second))
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: cs, helmFn: helmReleases("deployed")}
	a.opts.AllNamespaces = true
	if err := a.runStatus(context.Background()); err == nil || !strings.Contains(out.String(), "deleting for 5d") || strings.Contains(out.String(), "fresh") {
		t.Errorf("err=%v\n%s", err, out.String())
	}
}
