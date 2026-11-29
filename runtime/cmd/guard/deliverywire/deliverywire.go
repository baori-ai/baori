// Package deliverywire puts run output deliveries together for the guard: the start check of the declared addresses,
// the outbox store the engine writes runs through, and the keyed deliver- handler every wakes.Handler takes.
package deliverywire

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// NotArmed is the one line a guard logs when the project declares deliveries and no wake scheduler is armed: a guard
// on --wakes inside keeps its own time and has no one-time wakes, so no delivery attempt ever fires there.
const NotArmed = "deliveries are declared, but this guard arms no wakes (--wakes inside), so no run output is " +
	"delivered; run the guard with --wakes eventbridge to deliver, or poll GET /api/runs/<id>"

// Inputs is what the guard gives deliveries: its store, the scheduler it arms wakes with (nil under --wakes inside),
// the entries the declarations are read from at send time, a secret read by name, its clock, its log, when the
// invocation it runs in ends (zero on a server) and the fence every attempt leaves through (the zero fence in
// production).
type Inputs struct {
	Store         store.Store
	Scheduler     wakes.Scheduler
	Table         func() (*entries.Table, error)
	Secret        func(name string) string
	Now           func() time.Time
	Logger        *slog.Logger
	InvocationEnd time.Time
	Fence         connections.Fence
}

// Wired is deliveries as the guard uses them: the store the engine writes runs through, the outbox when a scheduler
// is armed and the store given otherwise, the keyed map a wakes.Handler takes, nil without a scheduler, and the
// owner's resend route for the caller it is given, nil without a scheduler.
type Wired struct {
	Store  store.Store
	Keyed  map[string]func(ctx context.Context, name string) error
	Resend func(caller delivery.Caller) http.Handler
}

// Build refuses a declaration the guard will not start with (a reserved or shared secret name, or one not set), then
// wires the outbox over the store when a scheduler is armed. A refused declaration still gives the store as it is, so
// the caller can close what it opened before it returns the error. With deliveries declared and no scheduler it logs
// NotArmed once and leaves the store as it is, so a run never reads as pending a send that cannot come.
func Build(in Inputs) (Wired, error) {
	table, _ := in.Table()
	if err := delivery.Check(table, in.secrets); err != nil {
		return Wired{Store: in.Store}, fmt.Errorf("guard: %w", err)
	}
	if in.Scheduler == nil {
		if table != nil && len(table.Deliveries) > 0 && in.Logger != nil {
			in.Logger.Warn(NotArmed)
		}
		return Wired{Store: in.Store}, nil
	}
	wired := in.wire()
	return Wired{Store: wired.Store, Keyed: wired.Keyed, Resend: wired.Handler.ResendRoute}, nil
}

// Keyed is the keyed deliver- handler alone, for guard wake, whose start already ran Build; nil without a scheduler.
func Keyed(in Inputs) map[string]func(ctx context.Context, name string) error {
	if in.Scheduler == nil {
		return nil
	}
	return in.wire().Keyed
}

func (in Inputs) wire() delivery.Wired {
	return delivery.New(delivery.Options{
		Store: in.Store, Scheduler: in.Scheduler, Table: in.Table, Secrets: in.secrets, Fence: in.Fence,
		Now: in.Now, Logger: in.Logger, Inline: true, InvocationEnd: in.InvocationEnd,
	})
}

func (in Inputs) secrets(name string) (string, bool) {
	value := in.Secret(name)
	return value, value != ""
}
