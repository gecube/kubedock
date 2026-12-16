package types

import (
	"fmt"
	"strconv"
	"time"
)

// LabelStartTimeout is the label to be used to set how long kubedock waits
// for the pod of a container to start, as a duration (e.g. 10m) or a
// number of seconds; it overrides --timeout for that container.
const LabelStartTimeout = "com.joyrex2001.kubedock.start-timeout"

// GetStartTimeout will return how many seconds kubedock waits for the pod
// of this container to start: the LabelStartTimeout label, else the given
// default.
func (co *Container) GetStartTimeout(def int) (int, error) {
	val, ok := co.Labels[LabelStartTimeout]
	if !ok {
		return def, nil
	}
	if secs, err := strconv.Atoi(val); err == nil {
		if secs <= 0 {
			return def, fmt.Errorf("invalid start timeout, must be positive: '%s'", val)
		}
		return secs, nil
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return def, fmt.Errorf("invalid start timeout, must be a duration or a number of seconds: '%s'", val)
	}
	secs := int(d.Round(time.Second) / time.Second)
	if secs <= 0 {
		return def, fmt.Errorf("invalid start timeout, must be at least 1s: '%s'", val)
	}
	return secs, nil
}
