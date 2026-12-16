package types

import (
	"fmt"
	"regexp"
)

// LabelRuntimeClass is the label to be used to run the pod of a container
// with a specific RuntimeClass (runtimeClassName).
const LabelRuntimeClass = "com.joyrex2001.kubedock.runtime-class"

// runtimeClassName is a valid RuntimeClass name (a DNS subdomain).
var runtimeClassName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// GetRuntimeClassName will return the runtime class name that should be
// used for the pod of this container: the one in the LabelRuntimeClass
// label, else the given one (from the pod template).
func (co *Container) GetRuntimeClassName(current *string) (*string, error) {
	name, ok := co.Labels[LabelRuntimeClass]
	if !ok {
		return current, nil
	}
	if len(name) > 253 || !runtimeClassName.MatchString(name) {
		return current, fmt.Errorf("invalid runtime class name: '%s'", name)
	}
	return &name, nil
}
