package why

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func TestCreateContainerCauseFollowsTheMessage(t *testing.T) {
	for _, tc := range []struct{ msg, title string }{
		{`container has runAsNonRoot and image has non-numeric user (curl_user), cannot verify user is non-root`, "user is a name"},
		{`container has runAsNonRoot and image will run as root`, "would run as root"},
		{`container's runAsUser breaks non-root policy`, "would run as root"},
		{`secret "db" not found`, "ConfigMap/Secret"},
		{`couldn't find key password in Secret shop/db`, "ConfigMap/Secret"},
		{`configmap "app" not found`, "ConfigMap/Secret"},
		{`failed to prepare subPath for volumeMount "data"`, "could not be created"},
	} {
		p := podWith(corev1.ContainerStatus{Name: "app", State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
			Reason: "CreateContainerConfigError", Message: tc.msg}}})
		c := top(t, Diagnose(Evidence{Pod: p, Now: now}))
		if !strings.Contains(c.Title, tc.title) {
			t.Errorf("%s: got %q, want %q", tc.msg, c.Title, tc.title)
		}
		if tc.title != "ConfigMap/Secret" && strings.Contains(c.Title+c.Hint, "ConfigMap") {
			t.Errorf("%s: must not point at ConfigMaps: %+v", tc.msg, c)
		}
	}
}
