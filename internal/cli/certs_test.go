package cli

import (
	"context"
	"testing"
	"time"

	certificatesv1 "k8s.io/api/certificates/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

func csr(name, node, signer string, age time.Duration, approved bool) *certificatesv1.CertificateSigningRequest {
	r := &certificatesv1.CertificateSigningRequest{
		ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(time.Now().Add(-age))},
		Spec:       certificatesv1.CertificateSigningRequestSpec{Username: "system:node:" + node, SignerName: signer},
	}
	if approved {
		r.Status.Conditions = []certificatesv1.CertificateSigningRequestCondition{{Type: certificatesv1.CertificateApproved}}
	}
	return r
}

func TestLoadCertRequestsCountsOnlyUnansweredServingRequests(t *testing.T) {
	serving := certificatesv1.KubeletServingSignerName
	objs := []runtime.Object{
		csr("p1", "w1", serving, 3*time.Hour, false),
		csr("p2", "w1", serving, time.Hour, false),
		csr("client", "w1", certificatesv1.KubeAPIServerClientKubeletSignerName, time.Hour, false),
		// w2 got a certificate after its old pending request
		csr("old", "w2", serving, 5*time.Hour, false),
		csr("ok", "w2", serving, time.Hour, true),
	}
	got := loadCertRequests(context.Background(), fake.NewSimpleClientset(objs...))
	if got["w1"].pending != 2 || time.Since(got["w1"].oldest) < 2*time.Hour {
		t.Errorf("w1 = %+v", got["w1"])
	}
	if got["w2"].pending != 0 {
		t.Errorf("w2 = %+v", got["w2"])
	}
}
