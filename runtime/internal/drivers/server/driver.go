// Package server is the server driver, the first implementation of drivers.Driver: a Baori runtime on the customer's
// own server. It starts and stops containers through the Engine seam, the container engine plus StartWith, keeps
// today's in-process timers through wakes.Inside, applies Pause, Stop and Emergency stop through the controls package,
// checks every image with imagesig before any change, keeps the releases runs pin, and never deletes data.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The tags every container carries, as the container engine labels it.
const (
	TagEnvironment = "baori.environment"
	TagRelease     = "baori.release"
	TagDigest      = "baori.digest"
	TagDriver      = "baori.driver"
)

// The kinds of item the inventory lists.
const (
	KindContainer   = "container"
	KindVolume      = "volume"
	KindRunDatabase = "run-database"
	KindWake        = "wake"
)

// The health codes.
const (
	HealthRunning     = "running"
	HealthAsleep      = "asleep"
	HealthNotDeployed = "not-deployed"
)

// The driver's own refusals.
var (
	ErrUnknownLocation    = errors.New("server driver: no such location")
	ErrUnknownEnvironment = errors.New("server driver: no such environment")
	ErrNoRelease          = errors.New("server driver: the environment has no release")
	ErrNothingKept        = errors.New("server driver: no kept release to roll back to")
	ErrUnknownWake        = errors.New("server driver: no such wake")
	ErrWakeKind           = errors.New("server driver: a wake is once or every")
	ErrName               = errors.New("server driver: an environment needs a name")
)

// Config is what the driver runs on. Key is the customer's trusted image key: there is no default, and with none every
// deploy is refused.
type Config struct {
	Key       cryptojob.PublicKey
	Engine    Engine
	Controls  Controls
	Scheduler wakes.Scheduler
	Migrate   Migrator
	Pins      Pins
	Door      FrontDoor
	State     State
	Project   string
	Dir       string
	Volumes   []string
	Who       string
	Clock     func() time.Time
	Log       *slog.Logger
}

// Driver is the server driver.
type Driver struct {
	cfg Config
	mu  sync.Mutex
}

var _ drivers.Driver = (*Driver)(nil)

// New gives the server driver over cfg, with in-process timers, an in-memory state and no pinned runs unless given.
func New(cfg Config) *Driver {
	if cfg.Scheduler == nil {
		cfg.Scheduler = wakes.Inside{}
	}
	if cfg.State == nil {
		cfg.State = &Memory{}
	}
	if cfg.Pins == nil {
		cfg.Pins = NonePinned{}
	}
	if cfg.Door == nil {
		cfg.Door = Recorded{}
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.Who == "" {
		cfg.Who = "deploy"
	}
	return &Driver{cfg: cfg}
}

// VerifyAccess names what the driver cannot reach. It reads only where the credentials are, never their values.
func (d *Driver) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	missing := []string{}
	if d.cfg.Engine == nil {
		missing = append(missing, "container engine")
	}
	if d.cfg.Key.ID == "" {
		missing = append(missing, "trusted image key")
	}
	if d.cfg.Controls == nil {
		missing = append(missing, "controls")
	}
	return drivers.Access{Missing: missing}, nil
}

var unsafe = regexp.MustCompile(`[^a-z0-9-]+`)

func slug(parts ...string) string {
	kept := []string{}
	for _, part := range parts {
		if cleaned := strings.Trim(unsafe.ReplaceAllString(strings.ToLower(part), "-"), "-"); cleaned != "" {
			kept = append(kept, cleaned)
		}
	}
	return strings.Join(kept, "-")
}

func locationID(location drivers.Location) string {
	return slug("server", location.Account, location.Region)
}

// CreateLocation names the server; it creates nothing outside it, and a second call gives the same location.
func (d *Driver) CreateLocation(_ context.Context, location drivers.Location) (drivers.LocationRef, error) {
	id := locationID(location)
	err := d.change(func(s *Snapshot) error {
		s.Locations[id] = LocationRecord{ID: id, Account: location.Account, Region: location.Region, Tags: location.Tags}
		return nil
	})
	return drivers.LocationRef{ID: id}, err
}

// AttachEnvironment names the environment's container, run database and data volumes; a second call keeps what the
// first made, and never changes a setting already set. Before it changes anything it checks whose the environment is
// (drivercommon.Settle), and an environment already attached keeps its id.
func (d *Driver) AttachEnvironment(_ context.Context, location drivers.LocationRef,
	environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	if slug(environment.Name) == "" {
		return drivers.EnvironmentRef{}, ErrName
	}
	id := ""
	err := d.change(func(s *Snapshot) error {
		if _, found := s.Locations[location.ID]; !found {
			return ErrUnknownLocation
		}
		own, err := owned(*s, location, environment)
		if err != nil {
			return err
		}
		id, environment = own.ID, own.Environment
		held, found := s.Environments[id]
		if !found {
			held = EnvironmentRecord{ID: id, Location: location.ID, Wakes: map[string]WakeRecord{}}
		}
		held.Name, held.Company, held.Tags = environment.Name, environment.Company, ownedTags(environment)
		held.Settings = settled(held.Settings, environment.Settings)
		s.Environments[id] = held
		return nil
	})
	return drivers.EnvironmentRef{Location: location, ID: id}, err
}

// ApplyScaling keeps the lanes, reserved lanes, memory and idle time before sleep.
func (d *Driver) ApplyScaling(_ context.Context, environment drivers.EnvironmentRef, scaling drivers.Scaling) error {
	return d.changeEnvironment(environment, func(_ *Snapshot, held *EnvironmentRecord) error {
		held.Scaling = ScalingRecord{
			Lanes: scaling.Lanes, Reserved: scaling.Reserved, MemoryMB: scaling.MemoryMB, SleepAfter: scaling.SleepAfter,
		}
		return nil
	})
}

// Wake starts the running release's container; the run database never sleeps.
func (d *Driver) Wake(_ context.Context, environment drivers.EnvironmentRef) error {
	return d.awake(environment, true)
}

// Sleep stops the running release's container and keeps every byte of the run database.
func (d *Driver) Sleep(_ context.Context, environment drivers.EnvironmentRef) error {
	return d.awake(environment, false)
}

func (d *Driver) awake(environment drivers.EnvironmentRef, awake bool) error {
	return d.changeEnvironment(environment, func(_ *Snapshot, held *EnvironmentRecord) error {
		if held.Current == "" {
			return ErrNoRelease
		}
		spec := d.spec(*held, held.Current)
		var err error
		if awake {
			err = d.cfg.Engine.Start(spec)
		} else {
			err = d.cfg.Engine.Stop(spec)
		}
		if err != nil {
			return fmt.Errorf("server driver: the container engine refused: %w", err)
		}
		held.Awake, held.LastSeen = awake, d.cfg.Clock()
		return nil
	})
}

// Health reads what the driver last saw, without waking anything.
func (d *Driver) Health(_ context.Context, environment drivers.EnvironmentRef) (drivers.Health, error) {
	held, err := d.environment(environment)
	code := HealthNotDeployed
	switch {
	case held.Current != "" && held.Awake:
		code = HealthRunning
	case held.Current != "":
		code = HealthAsleep
	}
	return drivers.Health{Code: code, LastSeen: held.LastSeen}, err
}

// Metrics reads the environment's numbers, without waking anything.
func (d *Driver) Metrics(_ context.Context, environment drivers.EnvironmentRef) (drivers.Metrics, error) {
	held, err := d.environment(environment)
	return drivers.Metrics{
		"lanes": float64(held.Scaling.Lanes), "reserved": float64(held.Scaling.Reserved),
		"memory_mb": float64(held.Scaling.MemoryMB), "releases_kept": float64(len(held.Kept)),
	}, err
}

// EstimateCost is always labelled an estimate: on the customer's own server it adds nothing to what the server costs.
func (d *Driver) EstimateCost(_ context.Context, environment drivers.EnvironmentRef,
	scaling drivers.Scaling,
) (drivers.Estimate, error) {
	var err error
	if environment != (drivers.EnvironmentRef{}) {
		_, err = d.environment(environment)
	}
	return drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: "USD", Monthly: 0,
		Basis: []string{
			"runs on the customer's own server, whose price is not included",
			fmt.Sprintf("%d lanes, %d reserved, %d MB each, kept within that server", scaling.Lanes, scaling.Reserved,
				scaling.MemoryMB),
		},
	}, err
}
