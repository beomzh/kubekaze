package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// failing is a cluster whose requests for the given resources ("*" for all) fail.
func failing(err error, resources ...string) *fake.Clientset {
	cs := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "shop"}})
	for _, r := range resources {
		cs.PrependReactor("*", r, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, err })
	}
	return cs
}

func TestUnreadableClusterIsNeverHealthy(t *testing.T) {
	unauthorized := apierrors.NewUnauthorized("Unauthorized")
	forbidden := apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "", nil)
	down := apierrors.NewServiceUnavailable("try later")
	for _, tc := range []struct {
		name string
		cs   *fake.Clientset
		want string
	}{
		{"expired login", failing(unauthorized, "*"), "rejected your credentials"},
		{"server error on one kind", failing(down, "pods"), "not a healthy result"},
		{"nothing may be listed", failing(forbidden, "*"), "not a healthy result"},
	} {
		for _, output := range []string{"text", "json"} {
			var out, errs strings.Builder
			a := &app{out: &out, err: &errs, kc: tc.cs, output: output}
			a.opts.Namespace = "shop"
			err := a.runStatus(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
				t.Errorf("status %s %s: err=%v out=%q", tc.name, output, err, out.String())
			}
		}
		var out, errs strings.Builder
		a := &app{out: &out, err: &errs, kc: tc.cs}
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "shop"}}
		if r, err := a.buildNsReport(context.Background(), tc.cs, ns, time.Now()); err == nil {
			t.Errorf("why ns %s: %+v", tc.name, r)
		}
	}
}

func TestPartlyForbiddenSaysWhatWasNotRead(t *testing.T) {
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: failing(apierrors.NewForbidden(schema.GroupResource{Resource: "jobs"}, "", nil), "jobs")}
	a.opts.Namespace = "shop"
	err := a.runStatus(context.Background())
	if err != nil || !strings.Contains(out.String(), "what could be read") || !strings.Contains(errs.String(), "jobs (forbidden)") {
		t.Errorf("err=%v out=%q errs=%q", err, out.String(), errs.String())
	}
}

func TestChangesDoesNotSayNoneWhenItCouldNotRead(t *testing.T) {
	var out, errs strings.Builder
	a := &app{out: &out, err: &errs, kc: failing(apierrors.NewUnauthorized("Unauthorized"), "*")}
	a.opts.Namespace = "shop"
	err := a.runChanges(context.Background(), "1h")
	if err == nil || !strings.Contains(err.Error(), "rejected your credentials") || out.Len() != 0 {
		t.Errorf("err=%v out=%q", err, out.String())
	}
}
