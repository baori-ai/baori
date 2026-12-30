// Package drivers is the B28 contract every place a Baori runtime can live implements: one interface, Driver, with
// the table's methods in the table's order, and neutral types only. A driver lives in its own sub-package and never
// redefines these types; nothing here names a provider.
package drivers

import (
	"context"
	"errors"
	"time"
)

// EstimateLabel is the one label every cost estimate carries, so an estimate never reads as a bill.
const EstimateLabel = "estimate"

// Wake kinds: a wake that fires once at At, and one that fires at At and then every Every.
const (
	WakeOnce  = "once"
	WakeEvery = "every"
)

// ErrPinned refuses removing or replacing a version a run still pins.
var ErrPinned = errors.New("drivers: this version is still pinned by a run")

// ErrNotSupported says a driver does not offer this method where it runs.
var ErrNotSupported = errors.New("drivers: this driver does not support that")

// ErrOtherOwner refuses an environment another application or project owns.
var ErrOtherOwner = errors.New("drivers: this environment belongs to another owner")

// ErrUnclaimed refuses an environment made before owner tags, until the person says once that it is theirs.
var ErrUnclaimed = errors.New("location-environment-unclaimed: this environment is there and names no owner")

// Driver is the B28 table: every method takes the caller's context first, and the order is the table's.
type Driver interface {
	VerifyAccess(ctx context.Context, credentials Credentials) (Access, error)
	CreateLocation(ctx context.Context, location Location) (LocationRef, error)
	AttachEnvironment(ctx context.Context, location LocationRef, environment Environment) (EnvironmentRef, error)
	Deploy(ctx context.Context, environment EnvironmentRef, image ImageRef) (Release, error)
	ApplyScaling(ctx context.Context, environment EnvironmentRef, scaling Scaling) error
	Wake(ctx context.Context, environment EnvironmentRef) error
	Sleep(ctx context.Context, environment EnvironmentRef) error
	Schedule(ctx context.Context, environment EnvironmentRef, wake Wake) error
	Unschedule(ctx context.Context, environment EnvironmentRef, wakeID string) error
	Pause(ctx context.Context, environment EnvironmentRef, target Target) error
	Stop(ctx context.Context, environment EnvironmentRef, target Target) error
	EmergencyStop(ctx context.Context, environment EnvironmentRef) error
	Health(ctx context.Context, environment EnvironmentRef) (Health, error)
	Metrics(ctx context.Context, environment EnvironmentRef) (Metrics, error)
	// EstimateCost needs no environment: with the zero EnvironmentRef it prices one that is not made yet.
	EstimateCost(ctx context.Context, environment EnvironmentRef, scaling Scaling) (Estimate, error)
	Inventory(ctx context.Context, location LocationRef) ([]Item, error)
	Remove(ctx context.Context, environment EnvironmentRef) (Removed, error)
}

// Credentials names where the customer's credentials are read from, never the values themselves.
type Credentials struct {
	Source string
}

// Access is what a check of the credentials found: the permissions missing and the ones granted beyond the need.
type Access struct {
	Missing []string
	Extra   []string
}

// Location is the customer's account and region a runtime is placed in, with the tags every resource carries.
type Location struct {
	Account string
	Region  string
	Tags    map[string]string
}

// LocationRef names a created location.
type LocationRef struct {
	ID string
}

// OwnerChecker is a driver that says, reading only, whether an attach would meet an environment of another owner
// (ErrOtherOwner) or of none (ErrUnclaimed), so a caller can ask before CreateLocation writes anything.
type OwnerChecker interface {
	CheckOwner(ctx context.Context, location Location, environment Environment) error
}

// Environment is one named environment of a company inside a location. Application is set when it is named: it joins
// the environment's id, so two applications of one company never share one. Project is the name of the project that
// attaches it. The owner is the application, or the project when none is named, and an attach that names neither owns
// nothing. Attached is the id an earlier attach gave, which is used as it is. Claim says a person chose to own an
// environment that names no owner. Settings are the runtime's own settings, such
// as BAORI_TRUST_POLICY_DIGEST: the first attach sets them and a later attach never changes one already set. They
// hold no secret, key or policy material.
type Environment struct {
	Name     string
	Company  string
	Tags     map[string]string
	Settings map[string]string

	Application string
	Project     string
	Attached    string
	Claim       bool
}

// EnvironmentRef names an attached environment and the location it is in.
type EnvironmentRef struct {
	Location LocationRef
	ID       string
}

// ImageRef is a signed image pinned by digest: Digest is sha256:<64 hex>, Payload is the cosign simple-signing
// payload and Signature its signature, both travelling with the image.
type ImageRef struct {
	Repository string
	Digest     string
	Payload    []byte
	Signature  []byte
}

// Release is what a deploy left running and the earlier digests it kept because a run still pins them.
type Release struct {
	Digest string
	Kept   []string
}

// Scaling is how many lanes run, how many are kept warm, the memory each has and the idle time before sleep.
type Scaling struct {
	Lanes      int
	Reserved   int
	MemoryMB   int
	SleepAfter time.Duration
}

// Wake is a scheduled wake of an agent: Kind is WakeOnce or WakeEvery.
type Wake struct {
	ID     string
	Kind   string
	Target string
	At     time.Time
	Every  time.Duration
}

// Target names what a pause or stop is for: an agent, or one run of it.
type Target struct {
	Agent string
	Run   string
}

// Health is the environment's health code and when it was last seen.
type Health struct {
	Code     string
	LastSeen time.Time
}

// Metrics is the environment's named readings.
type Metrics map[string]float64

// Estimate is a cost estimate: Label is always EstimateLabel, and Basis says what it was worked out from.
type Estimate struct {
	Label    string
	Currency string
	Monthly  float64
	Basis    []string
}

// Item is one thing a driver created, by kind, id and tags.
type Item struct {
	Kind string
	ID   string
	Tags map[string]string
}

// Removed is what a removal stopped and the data it kept. Kept names, in the location gate's own words, every part that
// stays; a driver the gate does not serve leaves it empty.
type Removed struct {
	Stopped  []Item
	KeptData []Item
	Kept     []Part
}

// Part is one part of an environment by its gate-upload.json KeptPart kind and its name, never an ARN or an address.
type Part struct {
	Kind string
	Name string
}
