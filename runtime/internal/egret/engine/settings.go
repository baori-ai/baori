package engine

import (
	"regexp"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// settingName is the only shape a setting's name may take: a BAORI_ name in capitals.
var settingName = regexp.MustCompile(`^BAORI_[A-Z0-9_]{1,64}$`)

// settingValue is a plain printable value with no space or control character; it is at most maxValue bytes.
var settingValue = regexp.MustCompile(`^[\x21-\x7e]+$`)

const maxValue = 1024

// StartWith is Start with the runtime's settings in the container's environment, such as
// BAORI_TRUST_POLICY_DIGEST. A setting whose name is not a BAORI_ name, or whose value is empty, carries a space or a
// control character, is refused before any call reaches the engine.
func (d *Docker) StartWith(spec egret.ContainerSpec, settings map[string]string) error {
	env, err := envOf(settings)
	if err != nil {
		return err
	}
	return d.start(spec, env)
}

// envOf gives the settings as NAME=value lines in name order, so the same settings always send the same body.
func envOf(settings map[string]string) ([]string, error) {
	env := make([]string, 0, len(settings))
	for name, value := range settings {
		if !settingName.MatchString(name) || !settingValue.MatchString(value) || len(value) > maxValue {
			return nil, ErrRefused
		}
		env = append(env, name+"="+value)
	}
	slices.Sort(env)
	return env, nil
}
