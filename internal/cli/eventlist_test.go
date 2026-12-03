package cli

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// pages serves n pages of eventPage events each, then fails with fail if set.
func pages(n int, fail error, seen *[]metav1.ListOptions) listEvents {
	i := 0
	return func(o metav1.ListOptions) (*corev1.EventList, error) {
		*seen = append(*seen, o)
		if i == n && fail != nil {
			return nil, fail
		}
		i++
		l := &corev1.EventList{Items: make([]corev1.Event, eventPage)}
		if i < n || fail != nil {
			l.Continue = "next"
		}
		return l, nil
	}
}

func TestPageEventsReadsAllPagesWithLimitAndSelector(t *testing.T) {
	var seen []metav1.ListOptions
	got, err := pageEvents(pages(3, nil, &seen), "type=Warning", 0)
	if err != nil || got.partial || len(got.items) != 3*eventPage || len(seen) != 3 {
		t.Fatalf("err=%v partial=%v items=%d calls=%d", err, got.partial, len(got.items), len(seen))
	}
	for _, o := range seen {
		if o.Limit != eventPage || o.FieldSelector != "type=Warning" {
			t.Errorf("options %+v", o)
		}
	}
}

func TestPageEventsStopsAtTheCapAndOnExpiredToken(t *testing.T) {
	var seen []metav1.ListOptions
	got, err := pageEvents(pages(10, nil, &seen), "", 2*eventPage)
	if err != nil || !got.partial || len(seen) != 2 {
		t.Fatalf("cap: err=%v partial=%v calls=%d", err, got.partial, len(seen))
	}
	seen = nil
	got, err = pageEvents(pages(2, apierrors.NewResourceExpired("too old"), &seen), "", 0)
	if err != nil || !got.partial || len(got.items) != 2*eventPage {
		t.Fatalf("expired: err=%v partial=%v items=%d", err, got.partial, len(got.items))
	}
	seen = nil
	got, err = pageEvents(pages(3, context.DeadlineExceeded, &seen), "", 0)
	if err != nil || !got.partial || len(got.items) != 3*eventPage {
		t.Fatalf("deadline after some pages keeps what was read: err=%v partial=%v items=%d", err, got.partial, len(got.items))
	}
	seen = nil
	if _, err = pageEvents(pages(0, context.DeadlineExceeded, &seen), "", 0); err == nil {
		t.Error("a deadline before anything was read is an error")
	}
	seen = nil
	if _, err = pageEvents(pages(1, errors.New("boom"), &seen), "", 0); err == nil {
		t.Error("other errors must be returned")
	}
}

func TestCompleteNamespacesWhenTheListWasCut(t *testing.T) {
	// etcd orders by "namespace/name", so "a-b" comes before "a"
	for ns, want := range map[string]bool{"a-b": true, "a": true, "m": false, "z": false} {
		if got := readCompletely(ns, "m"); got != want {
			t.Errorf("readCompletely(%q) = %v", ns, got)
		}
	}
}

func TestServerSelectorPushesDownOnlyOneKnownType(t *testing.T) {
	for _, c := range []struct {
		sel   string
		types []string
		want  string
	}{
		{"", []string{"warning"}, "type=Warning"},
		{"involvedObject.name=p", []string{"Normal"}, "involvedObject.name=p,type=Normal"},
		{"", []string{"Warning", "Normal"}, ""},
		{"", []string{"Odd"}, ""},
		{"", nil, ""},
	} {
		if got := serverSelector(c.sel, c.types); got != c.want {
			t.Errorf("serverSelector(%q, %v) = %q, want %q", c.sel, c.types, got, c.want)
		}
	}
}
