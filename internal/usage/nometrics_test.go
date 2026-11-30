package usage

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestNodeWithoutMetricsIsListedFirstAsUnknown(t *testing.T) {
	nodes := []corev1.Node{{ObjectMeta: metav1.ObjectMeta{Name: "measured"}}, {ObjectMeta: metav1.ObjectMeta{Name: "silent"}}}
	got, err := Nodes([]byte(`{"items":[{"metadata":{"name":"measured"},"usage":{"cpu":"1","memory":"1Gi"}}]}`), nodes)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "silent" || !got[0].NoMetrics || got[1].NoMetrics {
		t.Fatalf("got %+v", got)
	}
}
