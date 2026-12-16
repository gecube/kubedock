package types

import "testing"

func TestGetStartTimeout(t *testing.T) {
	tests := []struct {
		label string
		set   bool
		out   int
		err   bool
	}{
		{set: false, out: 60},
		{label: "600", set: true, out: 600},
		{label: "10m", set: true, out: 600},
		{label: "90s", set: true, out: 90},
		{label: "0", set: true, out: 60, err: true},
		{label: "-5", set: true, out: 60, err: true},
		{label: "100ms", set: true, out: 60, err: true},
		{label: "soon", set: true, out: 60, err: true},
	}
	for i, tst := range tests {
		co := &Container{Labels: map[string]string{}}
		if tst.set {
			co.Labels[LabelStartTimeout] = tst.label
		}
		out, err := co.GetStartTimeout(60)
		if (err != nil) != tst.err {
			t.Errorf("failed test %d - unexpected error %v", i, err)
		}
		if out != tst.out {
			t.Errorf("failed test %d - expected %d, but got %d", i, tst.out, out)
		}
	}
}
