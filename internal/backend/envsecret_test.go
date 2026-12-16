package backend

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/joyrex2001/kubedock/internal/config"
	"github.com/joyrex2001/kubedock/internal/model/types"
)

func envSecretPodTemplate() *corev1.Pod {
	// need to force the pod status or StartContainer will return state=DeployFailed
	return &corev1.Pod{Status: corev1.PodStatus{
		ContainerStatuses: []corev1.ContainerStatus{
			{Name: "main", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}}},
		},
	}}
}

func TestStartContainerEnvSecrets(t *testing.T) {
	kub := &instance{namespace: "default", cli: fake.NewSimpleClientset(), podTemplate: envSecretPodTemplate(), timeOut: 10, envSecrets: true}
	tainr := &types.Container{ID: "rc752", ShortID: "tb303", Name: "f1spirit", Env: []string{"TOKEN=s3cr3t", "EMPTY="}}
	if _, err := kub.StartContainer(tainr); err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	o, err := kub.cli.(*fake.Clientset).Tracker().Get(schema.GroupVersionResource{Version: "v1", Resource: "pods"}, "default", "kubedock-f1spirit-tb303")
	if err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	env := o.(*corev1.Pod).Spec.Containers[0].Env
	if len(env) != 2 {
		t.Fatalf("expected 2 env vars, but got %v", env)
	}
	secrets, err := kub.cli.CoreV1().Secrets("default").List(context.Background(), metav1.ListOptions{})
	if err != nil || len(secrets.Items) != 1 {
		t.Fatalf("expected one secret, but got %v (%v)", secrets, err)
	}
	secret := secrets.Items[0]
	for i, want := range []struct{ name, value string }{{"TOKEN", "s3cr3t"}, {"EMPTY", ""}} {
		e := env[i]
		if e.Name != want.name || e.Value != "" || e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil {
			t.Fatalf("expected %s to refer to a secret, but got %+v", want.name, e)
		}
		ref := e.ValueFrom.SecretKeyRef
		if ref.Name != secret.Name || string(secret.Data[ref.Key]) != want.value {
			t.Errorf("expected %s=%q in secret %s, but got %q in %s", want.name, want.value, secret.Name, secret.Data[ref.Key], ref.Name)
		}
	}
	if secret.Labels[config.LabelContainerID] != "tb303" {
		t.Errorf("expected the secret to carry the container id label, but got %v", secret.Labels)
	}
	if len(secret.OwnerReferences) != 1 || secret.OwnerReferences[0].Kind != "Pod" || secret.OwnerReferences[0].Name != "kubedock-f1spirit-tb303" {
		t.Errorf("expected the pod to own the secret, but got %v", secret.OwnerReferences)
	}

	if err := kub.DeleteContainer(tainr); err != nil {
		t.Fatalf("unexpected error deleting container: %s", err)
	}
	secrets, _ = kub.cli.CoreV1().Secrets("default").List(context.Background(), metav1.ListOptions{})
	if len(secrets.Items) != 0 {
		t.Errorf("expected the secret to be deleted with the container, but got %v", secrets.Items)
	}
}

func TestStartContainerWithoutEnvSecrets(t *testing.T) {
	kub := &instance{namespace: "default", cli: fake.NewSimpleClientset(), podTemplate: envSecretPodTemplate(), timeOut: 10}
	tainr := &types.Container{ID: "rc752", ShortID: "tb303", Name: "f1spirit", Env: []string{"TOKEN=s3cr3t"}}
	if _, err := kub.StartContainer(tainr); err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	o, _ := kub.cli.(*fake.Clientset).Tracker().Get(schema.GroupVersionResource{Version: "v1", Resource: "pods"}, "default", "kubedock-f1spirit-tb303")
	env := o.(*corev1.Pod).Spec.Containers[0].Env
	if len(env) != 1 || env[0].Value != "s3cr3t" || env[0].ValueFrom != nil {
		t.Errorf("expected the value in the pod spec, but got %v", env)
	}
	secrets, _ := kub.cli.CoreV1().Secrets("default").List(context.Background(), metav1.ListOptions{})
	if len(secrets.Items) != 0 {
		t.Errorf("expected no secret, but got %v", secrets.Items)
	}
}

func TestStartContainerEnvSecretsDuplicate(t *testing.T) {
	kub := &instance{namespace: "default", cli: fake.NewSimpleClientset(), podTemplate: envSecretPodTemplate(), timeOut: 10, envSecrets: true}
	tainr := &types.Container{ID: "rc752", ShortID: "tb303", Name: "f1spirit", Env: []string{"TOKEN=s3cr3t"}}
	if _, err := kub.StartContainer(tainr); err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	// a duplicate start uses the existing pod, which has a secret of its own
	if _, err := kub.StartContainer(tainr); err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	secrets, _ := kub.cli.CoreV1().Secrets("default").List(context.Background(), metav1.ListOptions{})
	if len(secrets.Items) != 1 {
		t.Errorf("expected one secret after a duplicate start, but got %d", len(secrets.Items))
	}
}

func TestDeleteEnvSecretsOlderThan(t *testing.T) {
	old := metav1.NewTime(time.Now().Add(-2 * time.Hour))
	secret := func(name string, owned bool, created metav1.Time) *corev1.Secret {
		s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: "default", CreationTimestamp: created,
			Labels: map[string]string{config.LabelKubedock: "true"},
		}}
		if owned {
			s.OwnerReferences = []metav1.OwnerReference{{APIVersion: "v1", Kind: "Pod", Name: "p", UID: "u"}}
		}
		return s
	}
	kub := &instance{namespace: "default", envSecrets: true, cli: fake.NewSimpleClientset(
		secret("old-orphan", false, old),
		secret("old-owned", true, old),
		secret("new-orphan", false, metav1.Now()),
	)}
	if err := kub.DeleteEnvSecretsOlderThan(time.Hour); err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	secrets, _ := kub.cli.CoreV1().Secrets("default").List(context.Background(), metav1.ListOptions{})
	left := map[string]bool{}
	for _, s := range secrets.Items {
		left[s.Name] = true
	}
	if left["old-orphan"] || !left["old-owned"] || !left["new-orphan"] {
		t.Errorf("expected only old-orphan to be deleted, but %v are left", left)
	}
}
