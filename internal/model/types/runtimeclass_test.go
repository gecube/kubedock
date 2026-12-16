package types

import "testing"

func TestGetRuntimeClassName(t *testing.T) {
	tmpl := "runc"
	tests := []struct {
		label *string
		in    *string
		out   string
		err   bool
	}{
		{label: nil, in: nil, out: ""},
		{label: nil, in: &tmpl, out: "runc"},
		{label: strp("gvisor"), in: &tmpl, out: "gvisor"},
		{label: strp("kata.fc"), in: nil, out: "kata.fc"},
		{label: strp("Not_Valid"), in: &tmpl, out: "runc", err: true},
		{label: strp(""), in: &tmpl, out: "runc", err: true},
	}
	for i, tst := range tests {
		co := &Container{Labels: map[string]string{}}
		if tst.label != nil {
			co.Labels[LabelRuntimeClass] = *tst.label
		}
		out, err := co.GetRuntimeClassName(tst.in)
		if (err != nil) != tst.err {
			t.Errorf("failed test %d - unexpected error %v", i, err)
		}
		got := ""
		if out != nil {
			got = *out
		}
		if got != tst.out {
			t.Errorf("failed test %d - expected %q, but got %q", i, tst.out, got)
		}
	}
}

func strp(s string) *string { return &s }
