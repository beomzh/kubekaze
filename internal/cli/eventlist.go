package cli

import (
	"context"
	"errors"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// eventPage is how many events one request asks for. A busy or unhealthy
// cluster can hold more than a hundred thousand; fetching them in one response
// is hard on etcd and the API server.
const eventPage = 500

// eventList is the result of reading events page by page.
type eventList struct {
	items []corev1.Event
	rv    string // resource version, for watching
	// partial says reading stopped early: the cap was reached, or the server
	// expired the continue token on a slow cluster.
	partial bool
}

type listEvents func(metav1.ListOptions) (*corev1.EventList, error)

// pageEvents reads events with list, eventPage at a time, until the end or
// until max events (0 = no cap).
func pageEvents(list listEvents, fieldSelector string, max int) (eventList, error) {
	var out eventList
	opts := metav1.ListOptions{FieldSelector: fieldSelector, Limit: eventPage}
	for {
		page, err := list(opts)
		if err != nil {
			if len(out.items) > 0 && (apierrors.IsResourceExpired(err) || errors.Is(err, context.DeadlineExceeded)) {
				out.partial = true
				return out, nil
			}
			return out, err
		}
		out.items = append(out.items, page.Items...)
		out.rv = page.ResourceVersion
		if page.Continue == "" {
			return out, nil
		}
		if max > 0 && len(out.items) >= max {
			out.partial = true
			return out, nil
		}
		opts.Continue = page.Continue
	}
}

func readEvents(ctx context.Context, cs kubernetes.Interface, ns, fieldSelector string, max int) (eventList, error) {
	return pageEvents(func(o metav1.ListOptions) (*corev1.EventList, error) {
		return cs.CoreV1().Events(ns).List(ctx, o)
	}, fieldSelector, max)
}
