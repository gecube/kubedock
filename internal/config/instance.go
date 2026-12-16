package config

import (
	"fmt"
	"regexp"
)

// instanceIDFormat is the format of a stable instance id: it is used in a
// label value, and in the names of the lease and the records of the
// instance.
var instanceIDFormat = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// SetInstanceID replaces the random id of this instance with the given
// stable id (--instance-id), so that a restarted kubedock owns the
// resources of the previous process with the same id.
func SetInstanceID(id string) error {
	if len(id) > 40 || !instanceIDFormat.MatchString(id) {
		return fmt.Errorf("invalid instance id '%s': use at most 40 lower case letters, digits and '-', starting and ending with a letter or digit", id)
	}
	InstanceID = id
	SystemLabels[LabelInstanceID] = id
	return nil
}
