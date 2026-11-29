package keyedwire

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const branchRun = "run_b"

func slotAt() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }

type answers struct{ branch, due error }

func (a answers) HandleBranch(context.Context, string) error { return a.branch }

func (a answers) WaitDue(context.Context, string) error { return a.due }

type idle struct{}

func (idle) Wait() {}

type busy struct{ release chan struct{} }

func (b busy) Wait() { <-b.release }

// AC-15: a guard Lambda did not name a version for leaves the qualifier off, so the invoke reaches the unqualified
// function rather than a made-up version.
//
// @obligation AC-15
func TestAC15ABranchWakeWithNoFunctionVersionCarriesNoQualifier(t *testing.T) {
	if got := (selfInvoker{}).qualifier(); got != nil {
		t.Fatalf("no version gave the query %v", got)
	}
	if got := (selfInvoker{version: "12"}).qualifier().Get("Qualifier"); got != "12" {
		t.Fatalf("version 12 gave the qualifier %q", got)
	}
}

func TestEachKeyedWakeIsLoggedWithItsRunAndHowItEnded(t *testing.T) {
	var logs bytes.Buffer
	failed := errors.New("the store is down")
	keyed := Wakes(slog.New(slog.NewJSONHandler(&logs, nil)), answers{branch: branchrun.ErrRefused, due: failed},
		map[string]KeyHandler{wakes.DeliverPrefix: func(context.Context, string) error { return nil }})
	branch, _ := wakes.ForBranch(wakes.BranchKey{Run: branchRun, Group: "g", Branch: 1}, slotAt())
	deadline, _ := wakes.ForWaitDeadline(wakes.StepKey{Run: "run_w", Path: "p", Attempt: 1}, slotAt())
	delivery := wakes.DeliveryWake("run_d", 1, slotAt())
	if err := keyed[wakes.BranchPrefix](t.Context(), branch.Name); err != nil {
		t.Errorf("a refused branch wake gave %v, want handled", err)
	}
	if err := keyed[wakes.WaitDeadlinePrefix](t.Context(), deadline.Name); !errors.Is(err, failed) {
		t.Errorf("a failed deadline gave %v", err)
	}
	if err := keyed[wakes.DeliverPrefix](t.Context(), delivery.Name); err != nil {
		t.Errorf("a delivery gave %v", err)
	}
	wants := []string{
		`"runId":"` + branchRun + `","wake":"` + branch.Name + `","outcome":"refused"`,
		`"runId":"run_w","wake":"` + deadline.Name + `","outcome":"failed"`, `"runId":"run_d"`, `"outcome":"handled"`,
	}
	for _, want := range wants {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("the log lacks %s: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), failed.Error()) {
		t.Errorf("the log holds the error text: %s", logs.String())
	}
}

func TestAWakeIsOfTheRunItsNameOrStepCarriesElseItsNameOrTheDueTick(t *testing.T) {
	stepped := wakes.ForCheckBack("run_c", "p", 1, slotAt())
	branch, _ := wakes.ForBranch(wakes.BranchKey{Run: branchRun, Group: "g", Branch: 1}, slotAt())
	cases := map[string]wakes.Wake{
		"run_c": stepped, branchRun: branch, wakes.DailyName: {Name: wakes.DailyName}, DueRun: {},
	}
	for want, wake := range cases {
		if got := RunOfWake(wake); got != want {
			t.Errorf("the wake %s is of %s, want %s", wake.Name, got, want)
		}
	}
}

func TestOnlyTheCloudsThatHoldTheirWakesListenForTheJobStopSignal(t *testing.T) {
	for target, held := range map[string]bool{TargetAzure: true, TargetGoogle: true, TargetDigitalOcean: true, "": false} {
		env := func(string) string { return target }
		stop, unwire := JobStop(env)
		if HeldTarget(env) != held || (stop != nil) != held {
			t.Errorf("the target %q holds its wakes: %v, listens: %v", target, HeldTarget(env), stop != nil)
		}
		unwire()
	}
}

func TestWaitingEndsWhenTheEngineIsIdleOrTheStopSignalCame(t *testing.T) {
	WaitOrStop(t.Context(), idle{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	held := busy{release: make(chan struct{})}
	WaitOrStop(ctx, held)
	close(held.release)
}

func TestABranchInvokeTheFunctionRefusedNamesTheWakeAndTheFunction(t *testing.T) {
	status := http.StatusAccepted
	lambda := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	defer lambda.Close()
	env := map[string]string{
		"AWS_REGION": "eu-west-1", aws.EndpointKey: lambda.URL, call.KeyAccess: "fake-access",
		call.KeySecret: "fake-secret", FunctionNameKey: "baori-guard",
	}
	lookup := func(name string) string { return env[name] }
	if BranchInvoker(func(string) string { return "" }, "AWS_REGION", nil) != nil {
		t.Fatal("a guard off Lambda has an invocation seam")
	}
	wake, _ := wakes.ForBranch(wakes.BranchKey{Run: "run_a", Group: "both", Branch: 1}, slotAt())
	invoker := BranchInvoker(lookup, "AWS_REGION", nil)
	if err := invoker.Invoke(t.Context(), wake); err != nil {
		t.Fatalf("an accepted invoke gave %v", err)
	}
	status = http.StatusForbidden
	err := invoker.Invoke(t.Context(), wake)
	if err == nil || !strings.Contains(err.Error(), wake.Name) || !strings.Contains(err.Error(), "baori-guard") {
		t.Fatalf("a refused invoke gave %v", err)
	}
}
