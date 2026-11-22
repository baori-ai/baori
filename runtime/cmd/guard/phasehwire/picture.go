package phasehwire

import (
	"context"
	"crypto/rand"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/brain/rules"
	braintools "github.com/baori-ai/baori/runtime/internal/brain/tools"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

// pictured is the Brain's picture as wired: the table, the keyring and the sealed picture in front of them.
type pictured struct {
	table   *picturetable.Table
	keys    *picture.Keyring
	picture brain.Picture
	stuck   rules.Stuck
}

func (w *Wired) wirePicture() error {
	p := &w.picture
	p.table = picturetable.New(picturetable.Dialect{DB: w.d.DB, Tx: w.d.Tx, Q: w.d.Q}, w.in.Brain, w.in.Clock, w.in.IDs)
	p.keys = picture.NewKeyring(w.in.Sealer, DerivedVault{Root: w.in.MemoryRoot, Sealer: w.in.Sealer}, rand.Reader)
	p.picture = picture.Sealed{
		Picture: rules.Unhandled{Picture: p.table, Emit: w.emitToCaller}, Keys: p.keys, Settings: w.in.Brain,
	}
	p.stuck = rules.Stuck{Picture: p.picture, Flags: p.table, Now: w.in.Clock, Emit: w.emitToCaller}
	return braintools.Register(w.Registry, braintools.Deps{
		Picture: p.picture, Stuck: p.stuck, Now: w.in.Clock, Emit: w.emitToCaller,
	})
}

// Picture is the Brain's picture the board and the inputs read and write.
func (w *Wired) Picture() brain.Picture {
	return w.picture.picture
}

// emitToCaller leaves a custom event on the run that called the built-in tool, picture.filed, thing.stuck or
// happening.unhandled; outside a tool call there is no run to leave it on.
func (w *Wired) emitToCaller(ctx context.Context, _ string, name string, value map[string]any) {
	caller, called := builtin.CallerOf(ctx)
	if !called || caller.Run == "" {
		return
	}
	_ = runEvents{w.in.Store}.Emit(ctx, caller.Run, events.Custom(name, value))
}
