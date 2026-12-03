package cli

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/metadata"

	"github.com/beomzh/kubekaze/internal/helm"
)

// helmLabels select the Secrets Helm keeps for its releases.
const helmLabels = "owner=helm"

// listHelm returns the Helm release revisions in ns ("" = all namespaces). It
// reads only metadata, never the release body that holds the chart values.
// selector adds label conditions, e.g. "name=web".
func (a *app) listHelm(ctx context.Context, ns, selector string) ([]helm.Release, error) {
	if a.helmFn != nil {
		return a.helmFn(ctx, ns, selector)
	}
	if a.kc != nil {
		return nil, nil // tests with a fake cluster that did not ask for Helm
	}
	cfg, err := a.opts.REST()
	if err != nil {
		return nil, err
	}
	mc, err := metadata.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	sel := helmLabels
	if selector != "" {
		sel += "," + selector
	}
	var items []metav1.PartialObjectMetadata
	opts := metav1.ListOptions{LabelSelector: sel, Limit: 500}
	for {
		l, err := mc.Resource(corev1.SchemeGroupVersion.WithResource("secrets")).Namespace(ns).List(ctx, opts)
		if err != nil {
			return nil, err
		}
		items = append(items, l.Items...)
		if l.Continue == "" {
			break
		}
		opts.Continue = l.Continue
	}
	return helm.FromMetadata(items), nil
}
