package main

import (
	"context"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/server"
)

// start reads the settings (the --licences folder, the server stores the subject erase reaches), checks where wakes
// are armed, opens the store, then wires the guard over it. serve and guard wake refuse
// --wakes eventbridge off the Postgres store before it.
func start(ctx context.Context, s *serving) (kept, *engine.Engine, *server.Server, error) {
	withSecrets(s)
	s.env = withLicences(s.env, s.options.licences)
	phasehwire.RegisterServerStores(s.env)
	armer, err := wakesOf(*s)
	if err != nil {
		return kept{}, nil, nil, err
	}
	s.wakes = armer
	if armer != nil && !s.waking {
		s.rearm = make(chan struct{}, 1)
	}
	opened, err := startStore(ctx, s)
	if err != nil {
		return kept{}, nil, nil, err
	}
	if err := startHeld(ctx, s); err != nil {
		_ = opened.Close()
		return kept{}, nil, nil, err
	}
	e, api, err := wire(ctx, *s)
	if err != nil {
		_ = opened.Close()
		return kept{}, nil, nil, err
	}
	return opened, e, api, nil
}
