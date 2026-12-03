package why

import (
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func terminatingNS(ago time.Duration, conds ...corev1.NamespaceCondition) *corev1.Namespace {
	t := metav1.NewTime(now.Add(-ago))
	return &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "app", DeletionTimestamp: &t},
		Spec:       corev1.NamespaceSpec{Finalizers: []corev1.FinalizerName{"kubernetes"}},
		Status:     corev1.NamespaceStatus{Phase: corev1.NamespaceTerminating, Conditions: conds},
	}
}

func nsCond(t, msg string) corev1.NamespaceCondition {
	return corev1.NamespaceCondition{Type: corev1.NamespaceConditionType(t), Status: corev1.ConditionTrue, Message: msg}
}

func TestNamespaceNotTerminatingOrJustAskedIsNotDiagnosed(t *testing.T) {
	active := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "a"}}
	if c := DiagnoseNamespace(NamespaceEvidence{Namespace: active, Now: now}); c != nil {
		t.Errorf("active: %+v", c)
	}
	if c := DiagnoseNamespace(NamespaceEvidence{Namespace: terminatingNS(30 * time.Second), Now: now}); c != nil {
		t.Errorf("just deleted: %+v", c)
	}
}

func TestNamespaceBlockedByAnUnavailableAPIGroup(t *testing.T) {
	ns := terminatingNS(3*24*time.Hour, nsCond("NamespaceDeletionDiscoveryFailure", "Discovery failed for some groups, 1 failing: unable to retrieve the complete list of server APIs: metrics.k8s.io/v1beta1: stale GroupVersion discovery"))
	c := top(t, DiagnoseNamespace(NamespaceEvidence{Namespace: ns, Unavailable: []string{"metrics.k8s.io/v1beta1"}, Now: now}))
	if !strings.Contains(c.Title, "API groups do not answer") || !strings.Contains(strings.Join(c.Evidence, " "), "metrics.k8s.io/v1beta1") || !strings.Contains(c.Hint, "apiservice") {
		t.Errorf("%+v", c)
	}
}

func TestNamespaceBlockedByFinalizersNamesWhatWaits(t *testing.T) {
	since := now.Add(-48 * time.Hour)
	rem := []NsObject{
		{Kind: "Widget", Name: "w1", Deleting: true, Finalizers: []string{"example.com/cleanup"}, Since: since},
		{Kind: "Widget", Name: "w2", Deleting: true, Finalizers: []string{"example.com/cleanup"}, Since: since},
		{Kind: "ConfigMap", Name: "plain"},
	}
	causes := DiagnoseNamespace(NamespaceEvidence{Namespace: terminatingNS(48 * time.Hour), Remaining: rem, Now: now})
	c := top(t, causes)
	ev := strings.Join(c.Evidence, "\n")
	if !strings.Contains(c.Title, "2 object(s)") || !strings.Contains(ev, "widget/w1 waits for example.com/cleanup") || !strings.Contains(c.Hint, "reinstall") || !strings.Contains(c.Hint, "last resort") {
		t.Errorf("%+v", c)
	}
	if len(causes) != 1 {
		t.Errorf("the plain ConfigMap must not add a second cause while finalizers explain it: %+v", causes)
	}
}

func TestNamespaceStuckPodsContentFailureAndEmptyNamespace(t *testing.T) {
	pods := []NsObject{{Kind: "Pod", Name: "p", Deleting: true}}
	if c := top(t, DiagnoseNamespace(NamespaceEvidence{Namespace: terminatingNS(time.Hour), Remaining: pods, Now: now})); !strings.Contains(c.Title, "stuck terminating") || !strings.Contains(c.Hint, "why nodes") {
		t.Errorf("pods: %+v", c)
	}
	ns := terminatingNS(time.Hour, nsCond("NamespaceDeletionContentFailure", "Failed to delete all resource types, 1 remaining: admission webhook denied the request"))
	if c := top(t, DiagnoseNamespace(NamespaceEvidence{Namespace: ns, Now: now})); !strings.Contains(c.Title, "failed") || !strings.Contains(c.Hint, "webhook") {
		t.Errorf("content failure: %+v", c)
	}
	if c := top(t, DiagnoseNamespace(NamespaceEvidence{Namespace: terminatingNS(time.Hour), Now: now})); !strings.Contains(c.Title, "own finalizer") {
		t.Errorf("empty: %+v", c)
	}
}

func TestNamespaceNamesTheBrokenAPIServiceAndTheCircularCase(t *testing.T) {
	ns := terminatingNS(44*time.Hour, nsCond("NamespaceDeletionDiscoveryFailure", "Discovery failed"))
	ns.Name = "apm"
	c := top(t, DiagnoseNamespace(NamespaceEvidence{Namespace: ns, Unavailable: []string{"external.metrics.k8s.io/v1beta1"},
		APIServices: []APIServiceInfo{{Name: "v1beta1.external.metrics.k8s.io", Service: "apm/hpa", Reason: "ServiceNotFound"}}, Now: now}))
	ev := strings.Join(c.Evidence, "\n")
	if !strings.Contains(ev, "apiservice v1beta1.external.metrics.k8s.io -> service apm/hpa: ServiceNotFound") ||
		!strings.Contains(c.Hint, "kubectl delete apiservice v1beta1.external.metrics.k8s.io") || !strings.Contains(c.Hint, "held that service itself") {
		t.Errorf("%+v", c)
	}
}
