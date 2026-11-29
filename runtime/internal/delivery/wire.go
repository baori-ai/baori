package delivery

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Options is what the guard gives deliveries: its store, the wake scheduler, the entries the declarations are read
// from at send time, the secrets reader, the fence, the clock, the wait between arming attempts and the log.
type Options struct {
	Store     store.Store
	Scheduler wakes.Scheduler
	Table     func() (*entries.Table, error)
	Secrets   func(name string) (string, bool)
	Fence     connections.Fence
	Now       func() time.Time
	Sleep     func(ctx context.Context, d time.Duration) error
	Logger    *slog.Logger
	// Holder names this process in the delivery lease; empty is pid-<pid>.
	Holder string
	// Inline sends attempt 1 at once from the guard that ends the run, the armed wake standing by.
	Inline bool
	// InvocationEnd is when the invocation ends, as guard wake is told; zero on a server. With less than
	// split.LowTime left the first attempt is left to the wake.
	InvocationEnd time.Time
}

// Wired is deliveries put together: the outbox store the engine writes runs through, the handler of deliver wakes,
// and the keyed map a wakes.Handler takes.
type Wired struct {
	Store   *Outbox
	Handler Handler
	Keyed   map[string]func(ctx context.Context, name string) error
}

// New puts deliveries together over the options. The handler writes through the store given, never the outbox.
func New(options Options) Wired {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	sleep := options.Sleep
	if sleep == nil {
		sleep = scheduler.SystemClock{}.Sleep
	}
	holder := options.Holder
	if holder == "" {
		holder = "pid-" + strconv.Itoa(os.Getpid())
	}
	handler := Handler{
		store: options.Store, table: options.Table, secrets: options.Secrets, scheduler: options.Scheduler,
		sender: Sender{Fence: options.Fence, Now: now}, now: now, logger: logger, holder: holder,
		calls: &atomic.Int64{},
	}
	arming := wakes.Arming{Scheduler: options.Scheduler, Sleep: sleep, Logger: logger}
	outbox := &Outbox{Store: options.Store, arming: arming, now: now, end: options.InvocationEnd}
	if options.Inline {
		outbox.inline = &handler
	}
	return Wired{
		Store:   outbox,
		Handler: handler,
		Keyed:   map[string]func(ctx context.Context, name string) error{wakes.DeliverPrefix: handler.Handle},
	}
}
