package types

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func TestGetTolerations(t *testing.T) {
	tmpl := []corev1.Toleration{{Key: "from-template", Operator: corev1.TolerationOpExists}}
	tests := []struct {
		label string
		in    []corev1.Toleration
		out   []corev1.Toleration
		err   bool
	}{
		{label: "", in: nil, out: nil},
		{label: "", in: tmpl, out: tmpl},
		{
			label: "pancake.tech/pool=pr-review:NoSchedule",
			out:   []corev1.Toleration{{Key: "pancake.tech/pool", Operator: corev1.TolerationOpEqual, Value: "pr-review", Effect: corev1.TaintEffectNoSchedule}},
		},
		{
			label: "review:NoExecute, dedicated",
			in:    tmpl,
			out: []corev1.Toleration{
				tmpl[0],
				{Key: "review", Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoExecute},
				{Key: "dedicated", Operator: corev1.TolerationOpExists},
			},
		},
		{label: "a=b:Sometimes", in: tmpl, out: tmpl, err: true},
		{label: "=b:NoSchedule", out: nil, err: true},
	}
	for i, tst := range tests {
		co := &Container{Labels: map[string]string{}}
		if tst.label != "" {
			co.Labels[LabelTolerations] = tst.label
		}
		out, err := co.GetTolerations(tst.in)
		if (err != nil) != tst.err {
			t.Errorf("failed test %d - unexpected error %v", i, err)
		}
		if !reflect.DeepEqual(out, tst.out) {
			t.Errorf("failed test %d - expected %v, but got %v", i, tst.out, out)
		}
	}
	// the template's tolerations are not changed
	co := &Container{Labels: map[string]string{LabelTolerations: "x"}}
	in := make([]corev1.Toleration, 1, 4)
	in[0] = tmpl[0]
	if _, err := co.GetTolerations(in); err != nil || len(in[:2][1].Key) != 0 {
		t.Errorf("the given slice was changed: %v", in[:2])
	}
}
