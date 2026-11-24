package eventbridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

const (
	utc       = "UTC"
	aMinuteOn = "at(2026-11-18T09:01:00)"
)

func bodyOf(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("the body %s is not JSON: %v", data, err)
	}
	return body
}

func field(body map[string]any, path ...string) any {
	var at any = body
	for _, name := range path {
		held, _ := at.(map[string]any)
		at = held[name]
	}
	return at
}

func routeWake() wakes.Wake {
	return wakes.Wake{Kind: wakes.KindRoute, Name: wakes.RouteName(entries.Route{Kind: "schedule", Agent: "refund"})}
}

func TestAC87OnceRepeatAndCancelAreSignedRequestsOfTheRightShape(t *testing.T) {
	f := newFake(t)
	client, at := driver(t, f)
	ctx := context.Background()
	later := at.now.Add(time.Hour).In(time.FixedZone("X", 7200))
	once := wakes.Wake{Kind: wakes.KindSweep, Name: "expire-approval_1", At: later}
	cadence := entries.Schedule{Cadence: "weekdays", Hour: new(9), Minute: new(30), Zone: "Europe/Amsterdam"}
	if err := errors.Join(client.Once(ctx, once), client.Repeat(ctx, routeWake(), cadence),
		client.Cancel(ctx, once), client.Cancel(ctx, once)); err != nil {
		t.Fatal(err)
	}
	seen := f.requests()
	if len(seen) != 4 {
		t.Fatalf("got %d requests", len(seen))
	}
	first, second := bodyOf(t, seen[0].Body), bodyOf(t, seen[1].Body)
	checks := map[string][2]any{
		"once method":     {seen[0].Method + " " + seen[0].Path, "POST /schedules/" + once.Name},
		"once expression": {first["ScheduleExpression"], "at(2026-11-18T10:00:00)"},
		"once zone":       {first["ScheduleExpressionTimezone"], utc},
		"once after":      {first["ActionAfterCompletion"], "DELETE"},
		"repeat path":     {seen[1].Path, "/schedules/" + routeWake().Name},
		"repeat cron":     {second["ScheduleExpression"], "cron(30 9 ? * MON-FRI *)"},
		"repeat zone":     {second["ScheduleExpressionTimezone"], "Europe/Amsterdam"},
		"repeat after":    {second["ActionAfterCompletion"], "NONE"},
		"cancel": {
			seen[2].Method + " " + seen[2].Path + "?groupName=" + queryOf(t, seen[2].Query).Get("groupName"),
			"DELETE /schedules/" + once.Name + "?groupName=" + group,
		},
		"service":      {strings.Contains(seen[0].Header.Get("Authorization"), "/eu-west-1/scheduler/aws4_request"), true},
		"token":        {seen[0].Header.Get("X-Amz-Security-Token"), tokenValue},
		"content type": {seen[0].Header.Get("Content-Type"), "application/json"},
	}
	for name, check := range checks {
		if check[0] != check[1] {
			t.Errorf("%s: got %v, want %v", name, check[0], check[1])
		}
	}
}

func TestAC95ACadenceChangedOnReloadIsCreatedThenUpdatedWithEveryFieldAndKeptOnce(t *testing.T) {
	f := newFake(t)
	client, _ := driver(t, f)
	ctx := context.Background()
	hourly := entries.Schedule{Cadence: hourly, Zone: utc}
	daily := entries.Schedule{Cadence: "daily", Hour: new(6), Minute: new(0), Zone: utc}
	if err := errors.Join(client.Repeat(ctx, routeWake(), hourly), client.Repeat(ctx, routeWake(), daily)); err != nil {
		t.Fatal(err)
	}
	seen := f.requests()
	methods := []string{}
	for _, one := range seen {
		methods = append(methods, one.Method)
	}
	if strings.Join(methods, " ") != "POST POST PUT" {
		t.Fatalf("got %v, want a create, a create refused with 409 and an update", methods)
	}
	update := bodyOf(t, seen[2].Body)
	for _, name := range []string{
		"GroupName", "ScheduleExpression", "ScheduleExpressionTimezone", "FlexibleTimeWindow", "ActionAfterCompletion",
		"State", "Target",
	} {
		if update[name] == nil {
			t.Errorf("the update leaves out %s", name)
		}
	}
	held := f.held()
	if len(held) != 1 || held[routeWake().Name]["ScheduleExpression"] != "cron(0 6 * * ? *)" {
		t.Errorf("the scheduler holds %v, want one schedule on the new cadence", held)
	}
}

func TestAC93AOneTimeWakeUnderAMinuteAheadIsArmedAMinuteFromNow(t *testing.T) {
	cases := []struct {
		name  string
		ahead time.Duration
		want  string
	}{
		{"in the past", -time.Hour, aMinuteOn},
		{"exactly now", 0, aMinuteOn},
		{"thirty seconds ahead", 30 * time.Second, aMinuteOn},
		{"two minutes ahead", 2 * time.Minute, "at(2026-11-18T09:02:00)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			client, at := driver(t, f)
			wake := wakes.Wake{Kind: wakes.KindSweep, Name: "remind-a", At: at.now.Add(tc.ahead)}
			if err := client.Once(context.Background(), wake); err != nil {
				t.Fatal(err)
			}
			body := bodyOf(t, f.requests()[0].Body)
			if body["ScheduleExpression"] != tc.want || body["ScheduleExpressionTimezone"] != utc {
				t.Errorf("got %v in %v, want %s in UTC", body["ScheduleExpression"], body["ScheduleExpressionTimezone"], tc.want)
			}
		})
	}
}

func TestAC112EveryScheduleCarriesTheRetryPolicyTheTargetAndNoDeadLetterQueue(t *testing.T) {
	f := newFake(t)
	client, at := driver(t, f)
	ctx := context.Background()
	if err := errors.Join(client.Once(ctx, wakes.ForPark("run_1", at.now.Add(time.Hour))),
		client.Repeat(ctx, routeWake(), entries.Schedule{Cadence: hourly, Zone: utc}),
		client.Repeat(ctx, routeWake(), entries.Schedule{Cadence: "everyMinutes", Every: 15, Zone: utc})); err != nil {
		t.Fatal(err)
	}
	for _, seen := range f.requests() {
		carriesThePolicyAndTarget(t, seen.Method+" "+seen.Path, bodyOf(t, seen.Body))
	}
}

func carriesThePolicyAndTarget(t *testing.T, request string, body map[string]any) {
	t.Helper()
	var input map[string]any
	_ = json.Unmarshal([]byte(field(body, "Target", "Input").(string)), &input)
	if field(body, "Target", "RetryPolicy", "MaximumEventAgeInSeconds") != float64(3600) ||
		field(body, "Target", "RetryPolicy", "MaximumRetryAttempts") != float64(5) ||
		field(body, "FlexibleTimeWindow", "Mode") != "OFF" || field(body, "Target", "Arn") != targetARN ||
		field(body, "Target", "RoleArn") != roleARN || input["at"] != eventbridge.ScheduledTime ||
		field(body, "Target", "DeadLetterConfig") != nil || body["GroupName"] != group || body["State"] != "ENABLED" {
		t.Errorf("%s sent %v", request, body)
	}
}
