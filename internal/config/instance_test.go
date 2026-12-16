package config

import "testing"

func TestSetInstanceID(t *testing.T) {
	orig := InstanceID
	defer func() { InstanceID = orig; SystemLabels[LabelInstanceID] = orig }()
	for _, id := range []string{"ci", "pr-review-1", "a"} {
		if err := SetInstanceID(id); err != nil || InstanceID != id || SystemLabels[LabelInstanceID] != id {
			t.Errorf("%s: unexpected error %v, or id not set (%s)", id, err, InstanceID)
		}
	}
	for _, id := range []string{"", "-ci", "ci-", "CI", "c_i", "a234567890123456789012345678901234567890x"} {
		if err := SetInstanceID(id); err == nil {
			t.Errorf("%s: expected an error", id)
		}
	}
}
