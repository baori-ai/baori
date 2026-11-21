package framewire

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	callersegret "github.com/baori-ai/baori/runtime/internal/callers/egret"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The settings of the Egret issuer: the connector key the code exchange is signed with, in the connector key form,
// and the permission snapshot version this runtime last verified, compared with the identity statement's.
const (
	ExchangeKey = "BAORI_EGRET_EXCHANGE_KEY"
	Snapshot    = "BAORI_EGRET_SNAPSHOT"
)

// errNoExchangeKey refuses an Egret console issuer with no key to sign the exchange with.
var errNoExchangeKey = errors.New("framewire: the console's issuer is Egret, and " + ExchangeKey + " is not set")

// SignIn is what the console sign-in is wired with beside its config: the step-up gate it holds confirmations for,
// and the Egret exchange when its issuer is Egret.
type SignIn struct {
	Gate      *stepup.Gate
	fresh     *console.FreshConfirmations
	exchanger console.Exchanger
}

// SignInInputs is the console config with what reading it gave: the issuer's key set and the fenced network to it.
type SignInInputs struct {
	Console callers.Console
	Keys    signing.KeyLookup
	Network http.RoundTripper
	Env     func(string) string
	Now     func() time.Time
	Logger  *slog.Logger
	// Challenges is the run database's challenge store every guard replica shares. Nil keeps them in this process,
	// for a guard whose store is in memory and so runs alone.
	Challenges stepup.Store
}

type wallClock func() time.Time

func (c wallClock) Now() time.Time { return c() }

func (c wallClock) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// NewSignIn builds the step-up gate of a console, confirmed by Egret's signed confirmations when Egret is its
// issuer and by a fresh sign-in otherwise.
func NewSignIn(in SignInInputs) (SignIn, error) {
	config := stepup.Config{Environment: in.Console.Environment, Audit: auditTo(in.Logger)}
	issuer := in.Console.Issuer
	if !issuer.Egret() {
		fresh := &console.FreshConfirmations{}
		gate := stepup.New(config, challengesOf(in), wallClock(in.Now), fresh)
		return SignIn{Gate: gate, fresh: fresh}, nil
	}
	encoded := egret.Secret(in.Env, ExchangeKey)
	if encoded == "" {
		return SignIn{}, errNoExchangeKey
	}
	key, err := egret.ParseKey(encoded)
	if err != nil {
		return SignIn{}, fmt.Errorf("framewire: %s: %w", ExchangeKey, err)
	}
	verifier := stepup.SignedConfirmations{Issuer: issuer.URL, Name: issuer.Name, Keys: in.Keys}
	gate := stepup.New(config, challengesOf(in), wallClock(in.Now), verifier)
	return SignIn{Gate: gate, exchanger: callersegret.New(callersegret.Options{
		Console: in.Console, Keys: in.Keys, Key: key, Network: in.Network, Now: in.Now, Holder: gate,
		Digest: digestOf(gate), Snapshot: snapshotOf(in.Env),
	})}, nil
}

// challengesOf is the shared challenge store, or one in this process when the guard has none.
func challengesOf(in SignInInputs) stepup.Store {
	if in.Challenges == nil {
		return stepup.NewMemoryStore()
	}
	return in.Challenges
}

// digestOf is the action digest a challenge was bound to, which the Egret confirmation must name.
func digestOf(gate *stepup.Gate) func(string) (string, error) {
	return func(id string) (string, error) {
		record, err := gate.Bound(context.Background(), id)
		return record.Digest, err
	}
}

// snapshotOf reads the snapshot version this runtime last verified, or checks none when it is not set.
func snapshotOf(env func(string) string) func() string {
	if env(Snapshot) == "" {
		return nil
	}
	return func() string { return env(Snapshot) }
}

// Wire gives the console's options the gate as the holder of confirmations, and the Egret exchange when there is one.
func (s SignIn) Wire(options *console.Options) {
	options.Holder = s.Gate
	if s.exchanger != nil {
		options.Exchanger = s.exchanger
	}
}

// Bind hands the made console to the fresh sign-in confirmations of a generic issuer.
func (s SignIn) Bind(made *console.Service) {
	if s.fresh != nil {
		s.fresh.Service = made
	}
}

func auditTo(logger *slog.Logger) func(stepup.AuditRecord) {
	return func(r stepup.AuditRecord) {
		logger.Info("step-up", slog.String("who", r.Who), slog.String("kind", string(r.Kind)),
			slog.String("target", r.Target), slog.String("outcome", r.Outcome), slog.String("method", r.Method),
			slog.Time("at", r.At))
	}
}
