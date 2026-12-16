package backend

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/joyrex2001/kubedock/internal/model/types"
)

func TestGetContainerStatusTerminationReason(t *testing.T) {
	tests := []struct {
		phase     corev1.PodPhase
		reason    string
		message   string
		term      *corev1.ContainerStateTerminated
		state     DeployState
		oomKilled bool
		exitError string
		err       bool
	}{
		{term: &corev1.ContainerStateTerminated{Reason: "Completed"}, state: DeployCompleted},
		{term: &corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 1}, phase: corev1.PodFailed, state: DeployCompleted},
		{term: &corev1.ContainerStateTerminated{Reason: "OOMKilled", ExitCode: 137}, phase: corev1.PodFailed, state: DeployCompleted, oomKilled: true},
		{term: &corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 137}, phase: corev1.PodFailed, reason: "DeadlineExceeded", message: "Pod was active on the node longer than the specified deadline", state: DeployCompleted, exitError: "DeadlineExceeded: Pod was active on the node longer than the specified deadline"},
		{term: &corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 137}, phase: corev1.PodFailed, reason: "Evicted", state: DeployCompleted, exitError: "Evicted"},
		{phase: corev1.PodFailed, reason: "DeadlineExceeded", state: DeployFailed, err: true},
	}
	for i, tst := range tests {
		statuses := []corev1.ContainerStatus{}
		if tst.term != nil {
			statuses = append(statuses, corev1.ContainerStatus{Name: "main", State: corev1.ContainerState{Terminated: tst.term}})
		}
		kub := &instance{
			namespace: "default",
			cli: fake.NewSimpleClientset(&corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "kubedock-f1spirit-tr909", Namespace: "default"},
				Status: corev1.PodStatus{
					Phase:             tst.phase,
					Reason:            tst.reason,
					Message:           tst.message,
					ContainerStatuses: statuses,
				},
			}),
		}
		tainr := &types.Container{ID: "rc752", ShortID: "tr909", Name: "f1spirit", OOMKilled: true, ExitError: "stale"}
		if tst.term == nil {
			tainr.OOMKilled = false
			tainr.ExitError = ""
		}
		state, err := kub.GetContainerStatus(tainr)
		if (err != nil) != tst.err {
			t.Errorf("failed test %d - unexpected error %v", i, err)
		}
		if tst.err && tst.reason != "" && (err == nil || !strings.Contains(err.Error(), tst.reason)) {
			t.Errorf("failed test %d - expected error to name %s, but got %v", i, tst.reason, err)
		}
		if state != tst.state {
			t.Errorf("failed test %d - expected state %d, but got %d", i, tst.state, state)
		}
		if tainr.OOMKilled != tst.oomKilled {
			t.Errorf("failed test %d - expected OOMKilled %t, but got %t", i, tst.oomKilled, tainr.OOMKilled)
		}
		if tainr.ExitError != tst.exitError {
			t.Errorf("failed test %d - expected ExitError %q, but got %q", i, tst.exitError, tainr.ExitError)
		}
	}
}
