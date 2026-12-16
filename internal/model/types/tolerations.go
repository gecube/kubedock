package types

import (
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// LabelTolerations is a comma-separated list of tolerations, each in the
// form key[=value][:effect], that are added to the pod of the container.
const LabelTolerations = "com.joyrex2001.kubedock.tolerations"

// GetTolerations will return the tolerations that should be applied for
// this container: the given tolerations (from the pod template), plus the
// ones in the LabelTolerations label. A toleration with a value uses the
// Equal operator, one without a value the Exists operator; one without an
// effect tolerates every effect.
func (co *Container) GetTolerations(tolerations []corev1.Toleration) ([]corev1.Toleration, error) {
	spec := co.Labels[LabelTolerations]
	if spec == "" {
		return tolerations, nil
	}
	res := append([]corev1.Toleration{}, tolerations...)
	for _, s := range strings.Split(spec, ",") {
		tol, err := parseToleration(strings.TrimSpace(s))
		if err != nil {
			return tolerations, err
		}
		res = append(res, tol)
	}
	return res, nil
}

// parseToleration parses a toleration in the form key[=value][:effect].
func parseToleration(s string) (corev1.Toleration, error) {
	tol := corev1.Toleration{}
	keyval, effect, hasEffect := strings.Cut(s, ":")
	if hasEffect {
		switch corev1.TaintEffect(effect) {
		case corev1.TaintEffectNoSchedule, corev1.TaintEffectPreferNoSchedule, corev1.TaintEffectNoExecute:
			tol.Effect = corev1.TaintEffect(effect)
		default:
			return tol, fmt.Errorf("toleration in wrong format, effect must be NoSchedule, PreferNoSchedule or NoExecute: '%s'", s)
		}
	}
	key, val, hasVal := strings.Cut(keyval, "=")
	if key == "" {
		return tol, fmt.Errorf("toleration in wrong format, must be key[=value][:effect]: '%s'", s)
	}
	tol.Key = key
	if hasVal {
		tol.Operator = corev1.TolerationOpEqual
		tol.Value = val
	} else {
		tol.Operator = corev1.TolerationOpExists
	}
	return tol, nil
}
