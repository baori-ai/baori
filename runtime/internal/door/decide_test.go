package door_test

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

const (
	deskName   = "desk"
	perMinute  = "min"
	deskKey    = "desk-secret-value"
	expiredKey = "expired-secret-value"
	otherKey   = "other-secret-value"
)

func moment() time.Time {
	return time.Date(2026, 11, 7, 6, 0, 0, 0, time.UTC)
}

func keyLine(name, value, permission, expires string) string {
	line := `{"name":"` + name + `","hash":"` + keys.Hash(value) + `","permissions":["` + permission + `"]`
	if expires != "" {
		line += `,"expires":"` + expires + `"`
	}
	return line + "}"
}

func newDoor(t *testing.T, live bool) *door.Door {
	t.Helper()
	text := `{"keys":[` + keyLine(deskName, deskKey, "support:*", "") + "," +
		keyLine("old", expiredKey, "support:*", "2026-01-01T00:00:00Z") + "," +
		keyLine("other", otherKey, "order-status:run", "") + `]}`
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return &door.Door{Keys: keys.NewStore(path), Limiter: door.NewLimiter(), Live: live}
}

func refundRoute() entries.Route {
	return entries.Route{
		Kind: entries.KindHTTP, Address: "/support/refunds", Agent: "refund", Group: "support",
		Auth:      entries.Auth{Kind: entries.AuthKey, Scope: "support"},
		RateLimit: &entries.RateLimit{Count: 60, Per: perMinute},
	}
}

func openRoute() entries.Route {
	return entries.Route{
		Kind: entries.KindHTTP, Address: "/order-status", Agent: "order-status",
		Auth: entries.Auth{Kind: entries.AuthNone}, Public: true,
	}
}

func TestAC19AWrongAndAnExpiredKeyGetTheSameRefusalAndAnInsufficientOneA403(t *testing.T) {
	d := newDoor(t, false)
	wrong := d.Admit(refundRoute(), door.Call{Bearer: "wrong", Now: moment()})
	expired := d.Admit(refundRoute(), door.Call{Bearer: expiredKey, Now: moment()})
	none := d.Admit(refundRoute(), door.Call{Now: moment(), Loopback: true})
	same := reflect.DeepEqual(wrong, expired) && reflect.DeepEqual(wrong, none)
	if !same || wrong.Status != http.StatusUnauthorized || wrong.Sentence != door.NoKey {
		t.Errorf("got %+v, %+v and %+v, want one 401", wrong, expired, none)
	}
	short := d.Admit(refundRoute(), door.Call{Bearer: otherKey, Now: moment()})
	if short.Status != http.StatusForbidden || short.Sentence != door.NotForKey {
		t.Errorf("got %+v, want 403", short)
	}
	good := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment()})
	if !good.Passed() || good.Actor != (events.Actor{Kind: events.ActorKey, Name: deskName}) {
		t.Errorf("got %+v, want the desk key as actor", good)
	}
}

func TestAC23OnlyLoopbackOnAPublicRouteStartsWithNoKey(t *testing.T) {
	d := newDoor(t, false)
	cases := []struct {
		route    entries.Route
		loopback bool
		want     int
	}{
		{openRoute(), true, 0},
		{openRoute(), false, http.StatusUnauthorized},
		{refundRoute(), true, http.StatusUnauthorized},
		{refundRoute(), false, http.StatusUnauthorized},
	}
	for _, c := range cases {
		got := d.Admit(c.route, door.Call{Loopback: c.loopback, Now: moment()})
		if got.Status != c.want {
			t.Errorf("%s from loopback %v: got %d, want %d", c.route.Address, c.loopback, got.Status, c.want)
		}
		if got.Passed() && got.Actor.Kind != events.ActorNone {
			t.Errorf("got actor %+v, want none", got.Actor)
		}
	}
}

func TestAC33TheDevKeyIsRefusedLiveAndRunsAsDevOnFakes(t *testing.T) {
	if got := newDoor(t, true).Admit(refundRoute(), door.Call{Bearer: keys.DevKey, Now: moment()}); got.Status != 401 {
		t.Errorf("got %+v, want 401 in live mode", got)
	}
	got := newDoor(t, false).Admit(refundRoute(), door.Call{Bearer: keys.DevKey, Loopback: true, Now: moment()})
	if !got.Passed() || got.Actor.Kind != events.ActorDev {
		t.Errorf("got %+v, want actor dev", got)
	}
}

func TestTD01M6JRYSMHTheDevKeyFromAnotherMachineIsRefusedOnFakes(t *testing.T) {
	got := newDoor(t, false).Identify(door.Call{Bearer: keys.DevKey, Now: moment()})
	if got.Status != 401 || got.Sentence != door.NoKey || got.Dev {
		t.Errorf("got %+v, want 401 with the no key sentence", got)
	}
}

// @obligation AC-97
// TestAgentKeysPassOnlyOnAMarkedCall proves the reserved agent- prefix: an agent- key passes only on a call the peers
// route marked in this process, and a plain key never passes on a marked call.
func TestAgentKeysPassOnlyOnAMarkedCall(t *testing.T) {
	text := `{"keys":[` + keyLine(door.AgentPrefix+"peers", "agent-value", "support:*", "") + "," +
		keyLine(deskName, deskKey, "support:*", "") + `]}`
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &door.Door{Keys: keys.NewStore(path), Limiter: door.NewLimiter()}
	cases := []struct {
		bearer string
		agent  bool
		passes bool
	}{
		{"agent-value", true, true}, {"agent-value", false, false}, {deskKey, true, false}, {deskKey, false, true},
	}
	for _, c := range cases {
		if got := d.Identify(door.Call{Bearer: c.bearer, Agent: c.agent, Now: moment()}).Passed(); got != c.passes {
			t.Errorf("%s marked %v passed %v, want %v", c.bearer, c.agent, got, c.passes)
		}
	}
}
