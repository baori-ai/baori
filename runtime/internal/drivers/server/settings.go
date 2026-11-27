package server

import (
	"errors"
	"maps"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// ErrSettings refuses starting a release with settings on an engine that cannot hand them to the container.
var ErrSettings = errors.New("server driver: the container engine cannot set the runtime's settings")

// Configured is a container engine that starts a container with the runtime's settings in its environment.
type Configured interface {
	StartWith(spec egret.ContainerSpec, settings map[string]string) error
}

// settled keeps every setting already held and adds only the ones not yet set, so a later attach changes none.
func settled(held, given map[string]string) map[string]string {
	if len(given) == 0 {
		return held
	}
	out := maps.Clone(held)
	if out == nil {
		out = map[string]string{}
	}
	for key, value := range given {
		if _, set := out[key]; !set {
			out[key] = value
		}
	}
	return out
}

// start starts a release with the environment's settings. With none, any engine will do; with some, the engine must
// carry them, or nothing starts.
func (d *Driver) start(held EnvironmentRecord, digest string) error {
	spec := d.spec(held, digest)
	if len(held.Settings) == 0 {
		return d.cfg.Engine.Start(spec)
	}
	configured, ok := d.cfg.Engine.(Configured)
	if !ok {
		return ErrSettings
	}
	return configured.StartWith(spec, maps.Clone(held.Settings))
}
