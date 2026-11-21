package server_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

func TestServerDriverPassesTheSuite(t *testing.T) {
	drivertest.Run(t, setupOf)
}

// @obligation AC-52
func TestRemoveNeverDeletesData(t *testing.T) {
	r := newRig(t, nil)
	drivertest.RemoveNeverDeletesData(t, r.setup)
	for _, call := range r.engine.seen() {
		if call[:4] != "star" && call[:4] != "stop" {
			t.Errorf("the engine was asked %q, want only start and stop", call)
		}
	}
}

// @obligation AC-53
func TestDeployKeepsPinnedVersions(t *testing.T) {
	drivertest.DeployKeepsPinnedVersions(t, setupOf(t))
}

// @obligation AC-54
func TestEstimateAlwaysLabelled(t *testing.T) {
	drivertest.EstimateAlwaysLabelled(t, setupOf(t))
}

// @obligation AC-59
func TestNoSecretInOutputs(t *testing.T) {
	drivertest.NoSecretInOutputs(t, setupOf(t))
}

func attached(t *testing.T, r rig) drivers.EnvironmentRef {
	t.Helper()
	return drivertest.Attach(t, r.setup)
}

// @obligation AC-58
func TestServerDriverTimersAndControls(t *testing.T) {
	timersStayInProcess(t)
	controlsFollowTheTable(t)
}

func timersStayInProcess(t *testing.T) {
	t.Helper()
	recorder := &wakestest.Recorder{}
	r := newRig(t, func(c *server.Config) { c.Scheduler = recorder })
	env := attached(t, r)
	ctx := t.Context()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for _, wake := range []drivers.Wake{
		{ID: "once-1", Kind: drivers.WakeOnce, Target: "agent", At: at},
		{ID: "every-1", Kind: drivers.WakeEvery, Target: "agent", At: at, Every: 30 * time.Minute},
	} {
		if err := r.driver.Schedule(ctx, env, wake); err != nil {
			t.Fatalf("Schedule %s: %v", wake.ID, err)
		}
	}
	if err := r.driver.Unschedule(ctx, env, "once-1"); err != nil {
		t.Fatalf("Unschedule: %v", err)
	}
	var verbs []string
	for _, call := range recorder.Calls() {
		verbs = append(verbs, call.Verb)
	}
	want := []string{wakestest.VerbOnce, wakestest.VerbRepeat, wakestest.VerbCancel}
	if !slices.Equal(verbs, want) || recorder.Of(wakestest.VerbRepeat)[0].Cadence.Every != 30 {
		t.Errorf("the scheduler got %v, want %v with a repeat every 30 minutes", verbs, want)
	}
	inside := newRig(t, nil)
	wake := drivers.Wake{ID: "w", Kind: drivers.WakeOnce}
	if err := inside.driver.Schedule(ctx, attached(t, inside), wake); err != nil {
		t.Errorf("the default in-process scheduler, wakes.Inside, refused: %v", err)
	}
}

func controlsFollowTheTable(t *testing.T) {
	t.Helper()
	table, err := controls.Load()
	if err != nil {
		t.Fatal(err)
	}
	service, err := controls.New(memoryControls(), fixed{})
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, func(c *server.Config) { c.Controls = service })
	env := attached(t, r)
	ctx := t.Context()
	steps := []struct {
		name   string
		apply  func() error
		action string
	}{
		{"pause", func() error { return r.driver.Pause(ctx, env, drivers.Target{Agent: "a", Run: "r"}) }, store.ControlPause},
		{"stop", func() error { return r.driver.Stop(ctx, env, drivers.Target{Agent: "a"}) }, store.ControlStop},
		{"emergency stop", func() error { return r.driver.EmergencyStop(ctx, env) }, store.ControlEmergencyStop},
	}
	for _, step := range steps {
		err := step.apply()
		state, _ := service.State()
		if _, inTable := table.Row(step.action); err != nil || state.Action != step.action || !inTable {
			t.Errorf("%s left the control %q (%v), want %q from the B7 table", step.name, state.Action, err, step.action)
		}
	}
	if err := r.driver.Pause(ctx, env, drivers.Target{}); err == nil {
		t.Errorf("a pause during an emergency stop was taken, want the B7 table's refusal")
	}
}

type unsettled struct{ err error }

func (u unsettled) Apply(controls.Request) (store.ControlState, error) {
	return store.ControlState{}, u.err
}

func TestControlsAnswers(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name     string
		controls server.Controls
		want     error
	}{
		{"no controls", nil, drivers.ErrNotSupported},
		{"in force, still settling", unsettled{controls.ErrUnsettled}, nil},
		{"not in force", unsettled{controls.ErrNotInForce}, controls.ErrNotInForce},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, func(cfg *server.Config) { cfg.Controls = c.controls })
			err := r.driver.Stop(ctx, attached(t, r), drivers.Target{})
			if !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestWakeRefusals(t *testing.T) {
	recorder := &wakestest.Recorder{}
	r := newRig(t, func(c *server.Config) { c.Scheduler = recorder })
	env := attached(t, r)
	ctx := t.Context()
	if err := r.driver.Schedule(ctx, env, drivers.Wake{ID: "w", Kind: "sometimes"}); !errors.Is(err, server.ErrWakeKind) {
		t.Errorf("an unknown kind gave %v", err)
	}
	if err := r.driver.Unschedule(ctx, env, "w"); !errors.Is(err, server.ErrUnknownWake) {
		t.Errorf("an unknown wake gave %v", err)
	}
	if err := r.driver.Schedule(ctx, env, drivers.Wake{ID: "w", Kind: drivers.WakeOnce}); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("refused")
	recorder.FailWith(func(wakestest.Call) error { return refused })
	if err := r.driver.Schedule(ctx, env, drivers.Wake{ID: "x", Kind: drivers.WakeOnce}); !errors.Is(err, refused) {
		t.Errorf("a refused arm gave %v", err)
	}
	if err := r.driver.Unschedule(ctx, env, "w"); !errors.Is(err, refused) {
		t.Errorf("a refused cancel gave %v", err)
	}
}

func TestAccessAndRefusals(t *testing.T) {
	ctx := t.Context()
	bare := server.New(server.Config{})
	access, err := bare.VerifyAccess(ctx, drivers.Credentials{Source: "env"})
	if err != nil || len(access.Missing) != 3 {
		t.Errorf("a bare driver gave %+v %v, want three missing", access, err)
	}
	r := newRig(t, nil)
	if access, _ := r.driver.VerifyAccess(ctx, drivers.Credentials{}); len(access.Missing) != 0 {
		t.Errorf("a full driver is missing %v", access.Missing)
	}
	nowhere, none := drivers.LocationRef{ID: "x"}, drivers.EnvironmentRef{ID: "none"}
	cases := []struct {
		name string
		call func() error
		want error
	}{
		{"an unknown location", func() error {
			_, err := r.driver.AttachEnvironment(ctx, nowhere, drivers.Environment{Name: "p"})
			return err
		}, server.ErrUnknownLocation},
		{"a nameless environment", func() error {
			_, err := r.driver.AttachEnvironment(ctx, nowhere, drivers.Environment{Name: "?"})
			return err
		}, server.ErrName},
		{"the inventory of an unknown location", func() error {
			_, err := r.driver.Inventory(ctx, nowhere)
			return err
		}, server.ErrUnknownLocation},
		{"scaling an unknown environment", func() error {
			return r.driver.ApplyScaling(ctx, none, drivers.Scaling{})
		}, server.ErrUnknownEnvironment},
		{"an emergency stop of an unknown environment", func() error {
			return r.driver.EmergencyStop(ctx, none)
		}, server.ErrUnknownEnvironment},
	}
	for _, c := range cases {
		if err := c.call(); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestAttachTwiceAndScaling(t *testing.T) {
	r := newRig(t, nil)
	env := attached(t, r)
	if again := attached(t, r); again != env {
		t.Errorf("attaching twice gave %+v and %+v", env, again)
	}
	if err := r.driver.ApplyScaling(t.Context(), env, drivers.Scaling{Lanes: 3, Reserved: 1, MemoryMB: 512}); err != nil {
		t.Fatal(err)
	}
	metrics, err := r.driver.Metrics(t.Context(), env)
	if err != nil || metrics["lanes"] != 3 || metrics["memory_mb"] != 512 {
		t.Errorf("metrics are %v %v", metrics, err)
	}
}

func TestWakeSleepAndHealth(t *testing.T) {
	r := newRig(t, nil)
	env := attached(t, r)
	ctx := t.Context()
	health := func(want string) {
		t.Helper()
		got, err := r.driver.Health(ctx, env)
		if err != nil || got.Code != want {
			t.Errorf("health is %q %v, want %q", got.Code, err, want)
		}
	}
	health(server.HealthNotDeployed)
	if err := r.driver.Wake(ctx, env); !errors.Is(err, server.ErrNoRelease) {
		t.Errorf("waking with no release gave %v", err)
	}
	drivertest.Deploy(t, r.setup, env, 1)
	health(server.HealthRunning)
	if err := r.driver.Sleep(ctx, env); err != nil {
		t.Fatal(err)
	}
	health(server.HealthAsleep)
	if err := r.driver.Wake(ctx, env); err != nil {
		t.Fatal(err)
	}
	health(server.HealthRunning)
	r.engine.failStop = errEngine
	if err := r.driver.Sleep(ctx, env); !errors.Is(err, errEngine) {
		t.Errorf("a refused stop gave %v", err)
	}
	if _, err := r.driver.Remove(ctx, env); !errors.Is(err, errEngine) {
		t.Errorf("a refused stop on remove gave %v", err)
	}
}
