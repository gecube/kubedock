package backend

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/joyrex2001/kubedock/internal/model/types"
)

func TestStartContainerAddsTolerations(t *testing.T) {
	// need to force the pod status or StartContainer will return state=DeployFailed
	pt := &corev1.Pod{
		Spec: corev1.PodSpec{Tolerations: []corev1.Toleration{{Key: "from-template", Operator: corev1.TolerationOpExists}}},
		Status: corev1.PodStatus{
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "main", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}}},
			},
		},
	}
	kub := &instance{namespace: "default", cli: fake.NewSimpleClientset(), podTemplate: pt, timeOut: 10}
	tainr := &types.Container{ID: "rc752", ShortID: "tb303", Name: "f1spirit", Labels: map[string]string{
		types.LabelTolerations: "pancake.tech/review=r1:NoSchedule",
	}}
	if _, err := kub.StartContainer(tainr); err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	o, err := kub.cli.(*fake.Clientset).Tracker().Get(schema.GroupVersionResource{Version: "v1", Resource: "pods"}, "default", "kubedock-f1spirit-tb303")
	if err != nil {
		t.Fatalf("unexpected error %s", err)
	}
	want := []corev1.Toleration{
		{Key: "from-template", Operator: corev1.TolerationOpExists},
		{Key: "pancake.tech/review", Operator: corev1.TolerationOpEqual, Value: "r1", Effect: corev1.TaintEffectNoSchedule},
	}
	if got := o.(*corev1.Pod).Spec.Tolerations; !reflect.DeepEqual(got, want) {
		t.Errorf("expected tolerations %v, but got %v", want, got)
	}
	if len(pt.Spec.Tolerations) != 1 {
		t.Errorf("the pod template was changed: %v", pt.Spec.Tolerations)
	}

	bad := &types.Container{ID: "rc753", ShortID: "tb304", Name: "f1spirit", Labels: map[string]string{types.LabelTolerations: "x:Never"}}
	if state, err := kub.StartContainer(bad); err == nil || state != DeployFailed {
		t.Errorf("expected a failed start for an invalid toleration, but got state %d, error %v", state, err)
	}
}
