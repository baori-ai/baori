package wakes_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

type armCase struct {
	name     string
	fail     error
	sleep    error
	attempts int
	waits    []time.Duration
	logged   string
}

func TestAC91ArmingTriesThreeTimesWithABoundedBackoffThenLogsTheWakeNotArmed(t *testing.T) {
	cases := []armCase{
		{"armed at once", nil, nil, 1, nil, ""},
		{
			"refused every time", &wakes.Refusal{Status: 403, Code: "AccessDeniedException"}, nil, 3,
			[]time.Duration{200 * time.Millisecond, 400 * time.Millisecond},
			`"status":403`,
		},
		{
			"a network failure", errBroken, nil, 3,
			[]time.Duration{200 * time.Millisecond, 400 * time.Millisecond},
			`"status":0`,
		},
		{"cancelled while waiting", errBroken, context.Canceled, 1, []time.Duration{200 * time.Millisecond}, "canceled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { armsAsTheCaseSays(t, tc) })
	}
}

func armsAsTheCaseSays(t *testing.T, tc armCase) {
	t.Helper()
	recorder := &wakestest.Recorder{}
	recorder.FailWith(func(wakestest.Call) error { return tc.fail })
	var logs bytes.Buffer
	var waits []time.Duration
	arming := wakes.Arming{
		Scheduler: recorder, Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
		Sleep: func(_ context.Context, d time.Duration) error {
			waits = append(waits, d)
			return tc.sleep
		},
	}
	wake := wakes.ForPark("run_1", slot())
	arming.Arm(context.Background(), slog.String("runId", "run_1"), wake)
	if len(recorder.Calls()) != tc.attempts || len(waits) != len(tc.waits) {
		t.Fatalf("got %d attempts and the waits %v", len(recorder.Calls()), waits)
	}
	if fmt.Sprint(waits) != fmt.Sprint(tc.waits) {
		t.Errorf("waited %v, want %v", waits, tc.waits)
	}
	if tc.logged != "" && (!strings.Contains(logs.String(), tc.logged) ||
		!strings.Contains(logs.String(), wake.Name) || !strings.Contains(logs.String(), "wake not armed")) {
		t.Errorf("got the log %s", logs.String())
	}
}
