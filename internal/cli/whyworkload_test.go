package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/beomzh/kubekaze/internal/term"
)

func deployment(wanted, updated int32, conds ...appsv1.DeploymentCondition) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a", Name: "web"},
		Spec:       appsv1.DeploymentSpec{Replicas: &wanted, Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}}},
		Status:     appsv1.DeploymentStatus{Replicas: updated, UpdatedReplicas: updated, Conditions: conds},
	}
}

func runWhyOn(t *testing.T, cs *fake.Clientset, ref string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	a := &app{out: &out, err: &bytes.Buffer{}, pal: term.Palette{}, kc: cs, output: "text"}
	a.opts.Namespace = "a"
	err := a.runWhy(context.Background(), ref, whyFlags{logLines: 5, max: 3})
	code := 0
	if e, ok := err.(exitCodeError); ok {
		code = e.code
	} else if err != nil {
		t.Fatal(err)
	}
	return out.String(), code
}

func TestWhyWorkloadWithoutPodsSaysWhyTheyAreNotCreated(t *testing.T) {
	cs := fake.NewSimpleClientset(deployment(2, 0, appsv1.DeploymentCondition{
		Type: appsv1.DeploymentReplicaFailure, Status: corev1.ConditionTrue,
		Message: `pods "web-1-x" is forbidden: exceeded quota: none, requested: pods=1`,
	}))
	out, code := runWhyOn(t, cs, "deploy/web")
	for _, want := range []string{"Deployment a/web", "0/2 pods created", "ResourceQuota"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if code != exitProblems || strings.Contains(out, "look healthy") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestWhyWorkloadReadsFailedCreateOfItsReplicaSet(t *testing.T) {
	yes, one := true, int32(1)
	cs := fake.NewSimpleClientset(deployment(1, 0),
		&appsv1.ReplicaSet{ObjectMeta: metav1.ObjectMeta{Namespace: "a", Name: "web-1",
			OwnerReferences: []metav1.OwnerReference{{Kind: "Deployment", Name: "web", Controller: &yes}}},
			Spec: appsv1.ReplicaSetSpec{Replicas: &one}},
		&corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "a", Name: "e"}, Type: "Warning", Reason: "FailedCreate",
			InvolvedObject: corev1.ObjectReference{Kind: "ReplicaSet", Name: "web-1"},
			Message:        `error looking up service account a/ghost: serviceaccount "ghost" not found`},
	)
	out, code := runWhyOn(t, cs, "deploy/web")
	if code != exitProblems || !strings.Contains(out, "ServiceAccount does not exist") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestWhyWorkloadScaledToZeroAndShortWithoutReason(t *testing.T) {
	out, code := runWhyOn(t, fake.NewSimpleClientset(deployment(0, 0)), "deploy/web")
	if code != 0 || !strings.Contains(out, "scaled to 0") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	out, code = runWhyOn(t, fake.NewSimpleClientset(deployment(1, 0)), "deploy/web")
	if code != exitProblems || !strings.Contains(out, "nothing recorded says why") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}
