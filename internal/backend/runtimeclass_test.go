package backend

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/joyrex2001/kubedock/internal/model/types"
)

func TestStartContainerSetsRuntimeClass(t *testing.T) {
	// need to force the pod status or StartContainer will return state=DeployFailed
	runc := "runc"
	pt := &corev1.Pod{
		Spec: corev1.PodSpec{RuntimeClassName: &runc},
		Status: corev1.PodStatus{
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "main", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}}},
			},
		},
	}
	tests := []struct {
		labels map[string]string
		want   string
	}{
		{labels: map[string]string{types.LabelRuntimeClass: "gvisor"}, want: "gvisor"},
		{labels: map[string]string{}, want: "runc"},
	}
	for i, tst := range tests {
		kub := &instance{namespace: "default", cli: fake.NewSimpleClientset(), podTemplate: pt, timeOut: 10}
		tainr := &types.Container{ID: "rc752", ShortID: "tb303", Name: "f1spirit", Labels: tst.labels}
		if _, err := kub.StartContainer(tainr); err != nil {
			t.Fatalf("failed test %d - unexpected error %s", i, err)
		}
		o, err := kub.cli.(*fake.Clientset).Tracker().Get(schema.GroupVersionResource{Version: "v1", Resource: "pods"}, "default", "kubedock-f1spirit-tb303")
		if err != nil {
			t.Fatalf("failed test %d - unexpected error %s", i, err)
		}
		got := o.(*corev1.Pod).Spec.RuntimeClassName
		if got == nil || *got != tst.want {
			t.Errorf("failed test %d - expected runtime class %s, but got %v", i, tst.want, got)
		}
	}
	if *pt.Spec.RuntimeClassName != "runc" {
		t.Errorf("the pod template was changed: %s", *pt.Spec.RuntimeClassName)
	}
}
