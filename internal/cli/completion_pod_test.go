package cli

import (
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestJoinKindArgs(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
		err  bool
	}{
		{[]string{"pod", "api-1"}, "pod/api-1", false}, {[]string{"deploy", "api"}, "deploy/api", false},
		{[]string{"ns", "shop"}, "ns/shop", false}, {[]string{"api-1"}, "api-1", false},
		{[]string{"notakind", "x"}, "", true}, {[]string{"pod/a", "b"}, "", true},
	} {
		got, err := joinKindArgs(c.in)
		if (err != nil) != c.err || (!c.err && strings.Join(got, " ") != c.want) {
			t.Errorf("joinKindArgs(%v) = %v, %v", c.in, got, err)
		}
	}
}

func TestPodAndNamespaceNamesAreCompleted(t *testing.T) {
	cs := fake.NewSimpleClientset(
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "openshift-backup-1", Namespace: "default"}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: "default"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "shop"}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "default"}})
	a := &app{kc: cs}
	a.opts.Namespace = "default"
	if got, _ := a.targetNames(nil, "pod/open", true, true); strings.Join(got, ",") != "pod/openshift-backup-1" {
		t.Errorf("pod/ completion: %v", got)
	}
	if got, _ := a.targetNames(nil, "ns/", true, true); strings.Join(got, ",") != "ns/shop" {
		t.Errorf("ns/ completion: %v", got)
	}
	if got, _ := a.targetNames(nil, "ns/", true, false); len(got) != 0 {
		t.Errorf("only why explains namespaces: %v", got)
	}
	if got, _ := a.targetNames(nil, "", true, true); !strings.Contains(strings.Join(got, ","), "pod/") {
		t.Errorf("pod/ must be offered: %v", got)
	}
	// "pod <TAB>" completes the bare names
	if got, _ := a.namesAfterKind(nil, "pod", "open", true, true); strings.Join(got, ",") != "openshift-backup-1" {
		t.Errorf("after kind word: %v", got)
	}
	if got, _ := a.completeWhyTargets(nil, []string{"deploy"}, ""); strings.Join(got, ",") != "api" {
		t.Errorf("why deploy <TAB>: %v", got)
	}
}
