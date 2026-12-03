package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/beomzh/kubekaze/internal/helm"
)

func helmReleases(status string) func(context.Context, string, string) ([]helm.Release, error) {
	return func(_ context.Context, ns, selector string) ([]helm.Release, error) {
		return []helm.Release{
			{Namespace: "shop", Name: "web", Revision: 1, Status: "deployed", Updated: time.Now().Add(-2 * time.Hour)},
			{Namespace: "shop", Name: "web", Revision: 2, Status: status, Updated: time.Now().Add(-time.Hour)},
		}, nil
	}
}

func TestStatusReportsFailedHelmRelease(t *testing.T) {
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: fake.NewSimpleClientset(), helmFn: helmReleases("failed")}
	a.opts.Namespace = "shop"
	err := a.runStatus(context.Background())
	if _, ok := err.(exitCodeError); !ok || !strings.Contains(out.String(), "HelmReleases") || !strings.Contains(out.String(), "revision 2 failed") {
		t.Errorf("err=%v\n%s", err, out.String())
	}
	out.Reset()
	a.helmFn = helmReleases("deployed")
	if err := a.runStatus(context.Background()); err != nil || !strings.Contains(out.String(), "healthy") {
		t.Errorf("a deployed release is healthy: err=%v\n%s", err, out.String())
	}
}

func TestWhyNamesTheHelmReleaseAndAddsACauseOnlyForABrokenPod(t *testing.T) {
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "shop",
		Annotations: map[string]string{"meta.helm.sh/release-name": "web", "meta.helm.sh/release-namespace": "shop"}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "shop"}}
	a := &app{kc: fake.NewSimpleClientset(dep, pod), helmFn: helmReleases("failed")}
	r := &whyReport{}
	c := a.helmOf(context.Background(), a.kc, pod, []string{"Deployment/web"}, r, time.Now())
	if r.Helm == nil || r.Helm.Revision != 2 || r.Helm.Status != "failed" || c == nil || !strings.Contains(c.Title, "failed") {
		t.Fatalf("helm=%+v cause=%+v", r.Helm, c)
	}
	r = &whyReport{}
	a.helmFn = helmReleases("deployed")
	if c := a.helmOf(context.Background(), a.kc, pod, []string{"Deployment/web"}, r, time.Now()); c != nil || r.Helm == nil {
		t.Errorf("deployed release: helm=%+v cause=%+v", r.Helm, c)
	}
	r = &whyReport{}
	plain := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "shop"}}
	if a.helmOf(context.Background(), a.kc, plain, nil, r, time.Now()); r.Helm != nil {
		t.Error("a pod without Helm annotations has no release")
	}
}
