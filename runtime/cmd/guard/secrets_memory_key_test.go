package main

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/secrets"
)

// beside is a second guard on the same key store, secrets folder and clock, started on its own.
func (g *secretsGuard) beside() *secretsGuard {
	g.t.Helper()
	second := *g
	second.s = serving{options: g.s.options, logger: g.s.logger, clock: g.clock, env: func(string) string { return "" }}
	withSecrets(&second.s)
	return &second
}

// @obligation AC-139
// Covers AC-139: the stored memory key is rotated under two running guards. Within the five minutes of the secrets
// cache both seal under the new key, a field sealed before opens in both, and a subject is still found, because its
// digest stays on the key read at start.
func TestAC139TwoRunningGuardsSealUnderARotatedMemoryKeyWithNoRestart(t *testing.T) {
	g := newSecretsGuard(t, nil)
	every := memoryKeyPeriod(t)
	g.clock.Set(time.Now().Add(-every - rotation.DefaultAnnounceLead - time.Hour))
	old, _ := memoryKeys(t)
	g.put(memoryrules.KeyEnv, old)
	other := g.beside()
	stores := map[string]*memorystep.Store{"the guard that rotates": g.started(), "the other guard": other.started()}
	context := []byte("bound")
	before := sealed(t, stores["the other guard"].Sealer)
	subject := memorytest.Digest(t, stores["the guard that rotates"].Key, "customer", "c-42")
	g.pass(every)
	if err := g.s.crypto.Rotate(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	announced := sealed(t, stores["the other guard"].Sealer)
	if opensUnder(t, storedEnvKey(t, old), announced, context) != nil {
		t.Error("a key that is only announced already seals")
	}
	g.pass(rotation.DefaultAnnounceLead + secrets.Cache - time.Second)
	rotated := currentMemoryKey(t, g.s.crypto.Store)
	for name, store := range stores {
		after := sealed(t, store.Sealer)
		if opensUnder(t, rotated, after, context) != nil || opensUnder(t, storedEnvKey(t, old), after, context) == nil {
			t.Errorf("%s does not seal a new field under the rotated key alone", name)
		}
		if opened, err := store.Sealer.OpenValue(before, context); opened != "bo@example.com" || err != nil {
			t.Errorf("%s opens a field sealed before the rotation as %v, %v", name, opened, err)
		}
		if memorytest.Digest(t, store.Key, "customer", "c-42") != subject {
			t.Errorf("%s no longer finds the same subject", name)
		}
	}
	g.clean(old)
}
