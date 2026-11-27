package server

import (
	"maps"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// Engine is the container engine the driver runs on: it starts and stops containers, and starts one with the
// runtime's settings in its environment, as runtime/internal/egret/engine does.
type Engine interface {
	egret.ContainerEngine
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

// start starts a release with the environment's settings in the container's environment, or plainly with none.
func (d *Driver) start(held EnvironmentRecord, digest string) error {
	spec := d.spec(held, digest)
	if len(held.Settings) == 0 {
		return d.cfg.Engine.Start(spec)
	}
	return d.cfg.Engine.StartWith(spec, maps.Clone(held.Settings))
}
