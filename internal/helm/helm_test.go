package helm

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func rel(name string, rev int, status string, ago time.Duration) Release {
	return Release{Namespace: "shop", Name: name, Revision: rev, Status: status, Updated: now.Add(-ago)}
}

func TestFromMetadataReadsLabelsOnly(t *testing.T) {
	mk := func(labels map[string]string) metav1.PartialObjectMetadata {
		return metav1.PartialObjectMetadata{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Labels: labels, CreationTimestamp: metav1.NewTime(now)}}
	}
	got := FromMetadata([]metav1.PartialObjectMetadata{
		mk(map[string]string{"owner": "helm", "name": "web", "version": "3", "status": "deployed"}),
		mk(map[string]string{"owner": "someone", "name": "x", "version": "1"}),
		mk(map[string]string{"owner": "helm", "name": "bad", "version": "x"}),
	})
	if len(got) != 1 || got[0].Name != "web" || got[0].Revision != 3 || got[0].Status != "deployed" {
		t.Fatalf("got %+v", got)
	}
}

func TestIssues(t *testing.T) {
	got := Issues([]Release{
		rel("ok", 1, "superseded", time.Hour), rel("ok", 2, "deployed", time.Minute),
		rel("upgrade-failed", 1, "deployed", time.Hour), rel("upgrade-failed", 2, "failed", time.Minute),
		rel("install-failed", 1, "failed", time.Hour),
		rel("stuck", 1, "deployed", 3*time.Hour), rel("stuck", 2, "pending-upgrade", 40*time.Minute),
		rel("busy", 1, "deployed", 3*time.Hour), rel("busy", 2, "pending-upgrade", 2*time.Minute),
	}, now)
	if len(got) != 3 || got[0].Release.Name != "install-failed" || !got[0].Critical {
		t.Fatalf("got %+v", got)
	}
	names := got[1].Release.Name + "," + got[2].Release.Name
	if names != "stuck,upgrade-failed" && names != "upgrade-failed,stuck" {
		t.Errorf("names = %s", names)
	}
	for _, i := range got[1:] {
		if i.Critical {
			t.Errorf("%s: a failed upgrade keeps serving, not critical", i.Release.Name)
		}
	}
}

func TestPick(t *testing.T) {
	r, ok := Pick([]Release{rel("web", 1, "superseded", time.Hour), rel("web", 4, "deployed", time.Minute)}, "shop", "web")
	if !ok || r.Revision != 4 {
		t.Errorf("got %+v %v", r, ok)
	}
	if _, ok := Pick(nil, "shop", "web"); ok {
		t.Error("nothing to pick")
	}
}
