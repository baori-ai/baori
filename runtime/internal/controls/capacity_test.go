package controls_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// What a cap is asked more than once, and who presses.
const (
	sayLower   = "lower"
	sayForget  = "forget"
	sayRestore = "restore"
	presser    = "sara"
)

// capped is a cap that writes down what it is asked, and can fail to go back.
type capped struct {
	asked []string
	stays bool
	// meanwhile is what another copy does while the cap goes down.
	meanwhile func()
}

func (c *capped) say(what string) error {
	c.asked = append(c.asked, what)
	return nil
}

func (c *capped) Lower(*int, bool, bool) error {
	if c.meanwhile != nil {
		c.meanwhile()
	}
	return c.say(sayLower)
}

func (c *capped) Restore(*int) error {
	if c.stays {
		return errors.New("refused")
	}
	return c.say(sayRestore)
}
func (c *capped) Forget() error { return c.say(sayForget) }
func (c *capped) Settle() error { return c.say("settle") }
func (c *capped) State() string { return capacity.Lowered }
func (c *capped) Earlier() *int { return nil }

//nolint:gocyclo // one scenario, read top to bottom
func TestTheCapFollowsAnEmergencyStopAloneAndAFailedRestoreKeepsTheStop(t *testing.T) {
	service, err := controls.New(memory.New(), scheduler.SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SettleCap(); err != nil || service.Capacity() != nil {
		t.Fatalf("a guard with no cap settled one: %v", err)
	}
	lanes := &capped{}
	service.Cap(lanes)
	apply := func(req controls.Request) error {
		req.Who, req.Revision = presser, -1
		_, err := service.Apply(req)
		return err
	}
	if err := errors.Join(apply(controls.Request{Action: store.ControlPause}), service.SettleCap()); err != nil ||
		len(lanes.asked) != 0 {
		t.Fatalf("a pause moved the cap: %v %v", lanes.asked, err)
	}
	if err := apply(controls.Request{Action: store.ControlEmergencyStop}); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	service.Handler(func(*http.Request) controls.Caller { return controls.Caller{Who: presser, Operator: true} }).
		ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, controls.Path, http.NoBody))
	if !strings.Contains(recorder.Body.String(), `"capacity":"lowered"`) || service.SettleCap() != nil {
		t.Fatalf("the controls read %s", recorder.Body)
	}
	lanes.stays = true
	var refused *controls.RefusedError
	err = apply(controls.Request{Action: store.ControlUndoEmergencyStop})
	if held, _ := service.State(); !errors.As(err, &refused) || refused.Sentence != controls.NotRestored ||
		held.Action != store.ControlEmergencyStop {
		t.Fatalf("a failed restore gave %v and left %s", err, held.Action)
	}
	if err := apply(controls.Request{Action: store.ControlUndoEmergencyStop, Capped: true}); err != nil {
		t.Fatal(err)
	}
	if want := []string{sayLower, "settle", "settle", sayForget}; !slices.Equal(lanes.asked, want) {
		t.Fatalf("the cap was asked %v, want %v", lanes.asked, want)
	}
}

// An undo runs to its end on another copy between the flag of a stop and its cap. The cap that then goes down has no
// stop in force, so it is put back.
//
// @obligation AC-89
func TestAC89AnUndoThatRunsWhileTheCapGoesDownWins(t *testing.T) {
	kept := memory.New()
	lanes := &capped{}
	copies := []*controls.Service{}
	for range 2 {
		service, err := controls.New(kept, scheduler.SystemClock{})
		if err != nil {
			t.Fatal(err)
		}
		service.Cap(lanes)
		copies = append(copies, service)
	}
	apply := func(at int, action string) {
		if _, err := copies[at].Apply(controls.Request{Action: action, Who: presser, Revision: -1}); err != nil {
			t.Fatal(err)
		}
	}
	lanes.meanwhile = func() { apply(1, store.ControlUndoEmergencyStop) }
	apply(0, store.ControlEmergencyStop)
	if want := []string{sayRestore, sayForget, sayLower, sayRestore, sayForget}; !slices.Equal(lanes.asked, want) {
		t.Fatalf("AC-89 the cap was asked %v, want %v", lanes.asked, want)
	}
}
