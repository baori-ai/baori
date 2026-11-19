package wakes_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

func fits(name string) bool {
	if name == "" || len(name) > wakes.NameLimit {
		return false
	}
	for _, r := range name {
		if !strings.ContainsRune("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-_.", r) {
			return false
		}
	}
	return true
}

func TestAC101EveryRouteGetsItsOwnNameAndEachFits64Characters(t *testing.T) {
	long := strings.Repeat("a", 80)
	routes := []entries.Route{
		{Kind: entries.KindSchedule, Agent: agent, Address: "daily at 09:00 UTC"},
		{Kind: entries.KindSchedule, Agent: agent, Address: "daily at 10:00 UTC"},
		{Kind: entries.KindSync, Set: "policies", Agent: agent, Address: "daily at 09:00 UTC"},
		{Kind: entries.KindSchedule, Agent: long + "x", Address: hourlyUTC},
		{Kind: entries.KindSchedule, Agent: long + "y", Address: hourlyUTC},
		{Kind: entries.KindSchedule, Agent: "ünïcode agent", Address: "every 5 minutes Europe/Amsterdam"},
	}
	seen := map[string]bool{}
	for _, route := range routes {
		name := wakes.RouteName(route)
		if !fits(name) || !strings.HasPrefix(name, wakes.RoutePrefix) || seen[name] {
			t.Errorf("route %+v got name %q, want a fitting route name of its own", route, name)
		}
		seen[name] = true
	}
	changed := routes[0]
	changed.Schedule = &entries.Schedule{Cadence: "hourly", Zone: utc}
	if wakes.RouteName(changed) != wakes.RouteName(routes[0]) {
		t.Error("a changed cadence changed the route's wake name")
	}
}

func TestAC101ApprovalAndParkWakeNamesFitAndStayApart(t *testing.T) {
	at := time.Date(2026, 11, 18, 9, 0, 0, 0, time.FixedZone("CET", 3600))
	cases := []struct {
		name string
		id   string
	}{
		{"short id", "approval_0000000000000000000000001"},
		{"long id", "approval_" + strings.Repeat("9", 70)},
		{"odd characters", "approval/with spaces"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			found := wakes.ForApproval(store.Approval{
				ID: tc.id, RemindAt: at, EscalateAt: at.Add(time.Hour),
				ExpiresAt: at.Add(2 * time.Hour),
			})
			park := wakes.ForPark("run_"+tc.id, at)
			names := namesOf(t, append(found, park))
			if len(found) != 3 || names != 4 {
				t.Errorf("got %+v and %+v, want three approval wakes and a park wake, all apart", found, park)
			}
		})
	}
	if found := wakes.ForApproval(store.Approval{ID: "a", ExpiresAt: at}); len(found) != 1 {
		t.Errorf("an approval with only a deadline gave %+v", found)
	}
}

func namesOf(t *testing.T, found []wakes.Wake) int {
	t.Helper()
	names := map[string]bool{}
	for _, wake := range found {
		names[wake.Name] = true
		if wake.Kind != wakes.KindSweep || !fits(wake.Name) || wake.At.Location() != time.UTC {
			t.Errorf("got %+v, want a fitting sweep wake in UTC", wake)
		}
	}
	return len(names)
}

func TestTheDailySweepIsASweepWakeOnceADayInUTC(t *testing.T) {
	daily, cadence := wakes.Daily()
	if daily.Kind != wakes.KindSweep || daily.Name != wakes.DailyName || cadence.Cadence != "daily" ||
		cadence.Zone != utc || cadence.Hour == nil {
		t.Errorf("got %+v on %+v", daily, cadence)
	}
}

func TestAC92AWakePayloadIsReadOnlyWhenItIsAWellFormedWake(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		ok      bool
	}{
		{"a route wake", `{"kind":"route","name":"route-abc","at":"2026-11-18T09:00:00Z"}`, true},
		{"a sweep wake", `{"kind":"sweep","name":"sweep-daily","at":"2026-11-18T03:00:00Z"}`, true},
		{"not JSON", `kind=route`, false},
		{"an unknown kind", `{"kind":"reboot","name":"route-abc","at":"2026-11-18T09:00:00Z"}`, false},
		{"a missing time", `{"kind":"route","name":"route-abc"}`, false},
		{"an unparsable time", `{"kind":"route","name":"route-abc","at":"tomorrow"}`, false},
		{"a time not in UTC", `{"kind":"route","name":"route-abc","at":"2026-11-18T09:00:00+01:00"}`, false},
		{"an empty name", `{"kind":"route","name":"","at":"2026-11-18T09:00:00Z"}`, false},
		{"a name too long", `{"kind":"route","name":"` + strings.Repeat("r", 65) + `","at":"2026-11-18T09:00:00Z"}`, false},
		{"a name with a slash", `{"kind":"route","name":"route/abc","at":"2026-11-18T09:00:00Z"}`, false},
		{"a check-back wake", `{"kind":"sweep","name":"checkback-r","at":"2026-11-18T09:00:00Z",` +
			`"step":{"run":"r","path":"verify","attempt":1}}`, true},
		{"a step with no attempt", `{"kind":"sweep","name":"checkback-r","at":"2026-11-18T09:00:00Z",` +
			`"step":{"run":"r","path":"verify"}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wake, err := wakes.Parse([]byte(tc.payload))
			if (err == nil) != tc.ok {
				t.Fatalf("got %+v and %v, want ok %v", wake, err, tc.ok)
			}
			if tc.ok && wake.At.Location() != time.UTC {
				t.Errorf("got the time %v, want it in UTC", wake.At)
			}
		})
	}
}

func TestTheInsideSchedulerArmsNothingAndARefusalNamesItsStatusAndCode(t *testing.T) {
	inside := wakes.Inside{}
	ctx := context.Background()
	if err := errors.Join(inside.Once(ctx, wakes.Wake{}), inside.Repeat(ctx, wakes.Wake{}, entries.Schedule{}),
		inside.Cancel(ctx, wakes.Wake{})); err != nil {
		t.Errorf("got %v", err)
	}
	refusal := fmt.Errorf("arming: %w", &wakes.Refusal{Status: 403, Code: "AccessDeniedException", Action: "POST"})
	var found *wakes.Refusal
	if !errors.As(refusal, &found) || !strings.Contains(refusal.Error(), "403 AccessDeniedException") {
		t.Errorf("got %v", refusal)
	}
}

func TestAC10AnApprovalWithASecondReminderGivesFourOneTimeWakes(t *testing.T) {
	at := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	for _, id := range []string{"apr_1", "approval_" + strings.Repeat("9", 70)} {
		found := wakes.ForApproval(store.Approval{
			ID: id, RemindAt: at, RemindAgainAt: at.Add(48 * time.Hour),
			EscalateAt: at.Add(96 * time.Hour), ExpiresAt: at.Add(144 * time.Hour),
		})
		if len(found) != 4 || namesOf(t, found) != 4 {
			t.Errorf("got %+v, want four apart one-time sweep wakes", found)
		}
		if len(found) == 4 && !found[1].At.Equal(at.Add(48*time.Hour)) {
			t.Errorf("got the second reminder at %v, want two days after the first", found[1].At)
		}
	}
	if found := wakes.ForApproval(store.Approval{ID: "a", RemindAt: at}); len(found) != 1 {
		t.Errorf("an approval with no second reminder gave %+v", found)
	}
}

func TestAC10ATicketWakeIsAOneTimeSweepAtItsDeadlineApartPerAttempt(t *testing.T) {
	at := time.Date(2026, 11, 18, 9, 0, 0, 0, time.FixedZone("CET", 3600))
	long := "run_" + strings.Repeat("7", 70)
	found := []wakes.Wake{
		wakes.ForTicket("run_1", "verify", 1, at), wakes.ForTicket("run_1", "verify", 2, at),
		wakes.ForTicket(long, "group.verify", 1, at), wakes.ForPark("run_1", at),
		wakes.ForCheckBack("run_1", "verify", 1, at),
	}
	if namesOf(t, found) != 5 || !found[0].At.Equal(at) || !strings.HasPrefix(found[2].Name, "deadline-") {
		t.Errorf("got %+v, want ticket wakes apart from each other and the park wake", found)
	}
}
