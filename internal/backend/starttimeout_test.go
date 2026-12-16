package backend

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/joyrex2001/kubedock/internal/model/types"
)

func TestStartContainerStartTimeoutLabel(t *testing.T) {
	// the pod never gets a status, so the start waits until it times out
	kub := &instance{namespace: "default", cli: fake.NewSimpleClientset(), podTemplate: &corev1.Pod{}, timeOut: 30}
	tainr := &types.Container{ID: "rc752", ShortID: "tb303", Name: "f1spirit", Labels: map[string]string{
		types.LabelStartTimeout: "1s",
	}}
	start := time.Now()
	state, err := kub.StartContainer(tainr)
	if err == nil || state != DeployFailed {
		t.Fatalf("expected a failed start, but got state %d, error %v", state, err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("expected the start to time out after the label's 1s, but it took %s", took)
	}

	bad := &types.Container{ID: "rc753", ShortID: "tb304", Name: "f1spirit", Labels: map[string]string{types.LabelStartTimeout: "never"}}
	if state, err := kub.StartContainer(bad); err == nil || state != DeployFailed {
		t.Errorf("expected a failed start for an invalid start timeout, but got state %d, error %v", state, err)
	}
}
