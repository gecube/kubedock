package backend

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog"

	"github.com/joyrex2001/kubedock/internal/config"
	ktypes "github.com/joyrex2001/kubedock/internal/model/types"
	"github.com/joyrex2001/kubedock/internal/util/stringid"
)

// createEnvSecret puts the environment of the given (main) container in a
// new secret, and replaces the values in its env with references to that
// secret, so the values are not in the pod spec. Every start gets a secret
// of its own, so that the secret of an earlier pod of the container, which
// is deleted with that pod, is never reused. It returns the name of the
// secret, or an empty string if there was nothing to do.
func (in *instance) createEnvSecret(tainr *ktypes.Container, container *corev1.Container) (string, error) {
	if !in.envSecrets || len(container.Env) == 0 {
		return "", nil
	}
	name := tainr.GetPodName() + "-env-" + stringid.GenerateRandomID()[:8]
	if len(name) > 253 {
		name = name[len(name)-253:]
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   in.namespace,
			Labels:      in.getLabels(nil, tainr),
			Annotations: in.getAnnotations(nil, tainr),
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{},
	}
	env := []corev1.EnvVar{}
	for i, e := range container.Env {
		if e.ValueFrom != nil {
			env = append(env, e)
			continue
		}
		key := fmt.Sprintf("env-%d", i)
		secret.Data[key] = []byte(e.Value)
		env = append(env, corev1.EnvVar{
			Name: e.Name,
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: name},
					Key:                  key,
				},
			},
		})
	}
	if _, err := in.cli.CoreV1().Secrets(in.namespace).Create(context.Background(), secret, metav1.CreateOptions{}); err != nil {
		return "", fmt.Errorf("error creating env secret: %w", err)
	}
	container.Env = env
	return name, nil
}

// ownEnvSecret makes the pod of the given container the owner of its env
// secret, so kubernetes deletes the secret with the pod. If the start used
// a pod that already existed (a duplicate start), that pod has a secret of
// its own, and the new one is deleted. A secret that could not be given an
// owner is still deleted with the container, by its labels.
func (in *instance) ownEnvSecret(tainr *ktypes.Container, secret string, duplicate bool) {
	if secret == "" {
		return
	}
	if duplicate {
		in.deleteEnvSecret(secret)
		return
	}
	pod, err := in.cli.CoreV1().Pods(in.namespace).Get(context.Background(), tainr.GetPodName(), metav1.GetOptions{})
	if err != nil {
		klog.Warningf("error setting owner of env secret %s: %s", secret, err)
		return
	}
	patch := fmt.Sprintf(`{"metadata":{"ownerReferences":[{"apiVersion":"v1","kind":"Pod","name":%q,"uid":%q}]}}`, pod.Name, pod.UID)
	if _, err := in.cli.CoreV1().Secrets(in.namespace).Patch(context.Background(), secret, types.MergePatchType, []byte(patch), metav1.PatchOptions{}); err != nil {
		klog.Warningf("error setting owner of env secret %s: %s", secret, err)
	}
}

// deleteEnvSecret deletes the env secret with the given name.
func (in *instance) deleteEnvSecret(secret string) {
	if err := in.cli.CoreV1().Secrets(in.namespace).Delete(context.Background(), secret, metav1.DeleteOptions{}); err != nil {
		klog.Warningf("error deleting env secret %s: %s", secret, err)
	}
}

// deleteEnvSecrets will delete the env secrets which match the given label
// selector; it does nothing if env secrets are disabled.
func (in *instance) deleteEnvSecrets(selector string) error {
	if !in.envSecrets {
		return nil
	}
	secrets, err := in.cli.CoreV1().Secrets(in.namespace).List(context.Background(), metav1.ListOptions{
		LabelSelector: selector,
	})
	if err != nil {
		return err
	}
	for _, s := range secrets.Items {
		if err := in.cli.CoreV1().Secrets(s.Namespace).Delete(context.Background(), s.Name, metav1.DeleteOptions{}); err != nil {
			return err
		}
	}
	return nil
}

// DeleteEnvSecretsOlderThan will delete the env secrets that are older than
// the given keepmax duration and have no owner (a secret with an owner is
// deleted with its pod); it does nothing if env secrets are disabled.
func (in *instance) DeleteEnvSecretsOlderThan(keepmax time.Duration) error {
	if !in.envSecrets {
		return nil
	}
	secrets, err := in.cli.CoreV1().Secrets(in.namespace).List(context.Background(), metav1.ListOptions{
		LabelSelector: config.LabelKubedock + "=true",
	})
	if err != nil {
		return err
	}
	for _, s := range secrets.Items {
		if len(s.OwnerReferences) == 0 && in.isOlderThan(s.ObjectMeta, keepmax) {
			klog.V(3).Infof("deleting env secret: %s", s.Name)
			if err := in.cli.CoreV1().Secrets(s.Namespace).Delete(context.Background(), s.Name, metav1.DeleteOptions{}); err != nil {
				return err
			}
		}
	}
	return nil
}
