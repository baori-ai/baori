package stepup_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
)

// @obligation AC-24
func TestFreshnessFromAuthTimeNotSession(t *testing.T) {
	r := newRig(t)
	stale := r.signed(9 * time.Hour)
	stale.LastActive = r.clock.Now()
	if got := r.gate.Judge(*stale); got != stepup.VerdictSignIn {
		t.Fatalf("a 9 hour old auth_time with a live session is judged %d, want a new sign-in", got)
	}
	noMethod := r.signed(time.Minute)
	noMethod.AMR = []string{"pwd"}
	if got := r.gate.Judge(*noMethod); got != stepup.VerdictSignIn {
		t.Fatalf("a sign-in without an accepted method is judged %d", got)
	}
	if got := r.gate.Judge(stepup.Signed{Person: person, AMR: []string{"webauthn"}}); got != stepup.VerdictSignIn {
		t.Fatalf("a sign-in without auth_time is judged %d", got)
	}
	future := r.signed(-time.Hour)
	if got := r.gate.Judge(*future); got != stepup.VerdictSignIn {
		t.Fatalf("an auth_time in the future is judged %d", got)
	}
}

// @obligation AC-25
func TestWindowBoundaries(t *testing.T) {
	r := newRig(t)
	screen := r.gate.Screen(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	open := func(s *stepup.Signed) (int, string) {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/console/secrets", nil)
		if s != nil {
			request = request.WithContext(stepup.WithSigned(request.Context(), *s))
		}
		recorder := httptest.NewRecorder()
		screen.ServeHTTP(recorder, request)
		var body map[string]any
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
		code, _ := body["code"].(string)
		return recorder.Code, code
	}
	cases := []struct {
		name   string
		signed *stepup.Signed
		status int
		code   string
	}{
		{"59:59 idle", r.signed(59*time.Minute + 59*time.Second), http.StatusNoContent, ""},
		{"60:00 idle", r.signed(60 * time.Minute), http.StatusUnauthorized, stepup.CodeStepUpRequired},
		{"8 hours", r.signed(8 * time.Hour), http.StatusUnauthorized, stepup.CodeSignInRequired},
		{"no person", nil, http.StatusUnauthorized, stepup.CodeSignInRequired},
	}
	for _, c := range cases {
		status, code := open(c.signed)
		if status != c.status || code != c.code {
			t.Fatalf("%s: got %d %q, want %d %q", c.name, status, code, c.status, c.code)
		}
	}
	active := r.signed(2 * time.Hour)
	active.LastActive = r.clock.Now().Add(-10 * time.Minute)
	if status, _ := open(active); status != http.StatusNoContent {
		t.Fatalf("activity within the idle window should keep the screen open, got %d", status)
	}
}

// @obligation AC-26
func TestAlwaysAskedKinds(t *testing.T) {
	r := newRig(t)
	for _, kind := range stepup.Kinds() {
		if kind == stepup.KindHighRiskApproval {
			continue
		}
		for attempt := range 2 {
			fresh := r.signed(time.Second)
			got := r.call(kind, `{"value":"x"}`, nil, fresh)
			must(t, got.status == http.StatusUnauthorized && got.body["code"] == stepup.CodeStepUpRequired,
				"%s attempt %d: got %d %v", kind, attempt, got.status, got.body)
			challenge, _ := got.body["challenge"].(map[string]any)
			url, _ := challenge["url"].(string)
			must(t, challenge["id"] != "" && strings.HasPrefix(url, stepup.DefaultPromptPath),
				"%s: the challenge is not named: %v", kind, challenge)
			r.clock.advance(20 * time.Second)
		}
	}
	first := r.call(stepup.KindSecret, `{}`, nil, r.signed(0))
	id := first.body["challenge"].(map[string]any)["id"].(string)
	record, _ := r.store.Challenge(context.Background(), id)
	token := r.confirm(stepup.Challenge{ID: id, Digest: record.Digest}, nil)
	ok := r.call(stepup.KindSecret, `{}`, map[string]string{
		stepup.HeaderChallenge: id, stepup.HeaderConfirmation: token,
	}, r.signed(0))
	must(t, ok.status == http.StatusNoContent, "a confirmed call was refused: %d %v", ok.status, ok.body)
	again := r.call(stepup.KindSecret, `{}`, nil, r.signed(0))
	must(t, again.status == http.StatusUnauthorized && again.body["code"] == stepup.CodeStepUpRequired,
		"a second call within a minute reused the confirmation: %d", again.status)
}

// @obligation AC-27
func TestConfirmationBoundToOneAction(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	action := secretAction(`{"value":"a"}`)
	c := r.challenge(action)
	token := r.confirm(c, nil)
	others := []stepup.Action{
		{Kind: stepup.KindDelete, Target: action.Target, BodyHash: action.BodyHash},
		{Kind: action.Kind, Target: "OTHER_KEY", BodyHash: action.BodyHash},
		secretAction(`{"value":"b"}`),
	}
	for _, other := range others {
		err := r.gate.Redeem(ctx, c.ID, token, other)
		must(t, errors.Is(err, stepup.ErrMismatch), "another action %v answered %v", other, err)
	}
	err := r.gate.Redeem(ctx, c.ID, token, action)
	must(t, err == nil, "the bound action was refused: %v", err)
	err = r.gate.Redeem(ctx, c.ID, token, action)
	must(t, errors.Is(err, stepup.ErrReplay), "a second redeem answered %v", err)
	for cause, want := range map[error]string{
		stepup.ErrUsed: stepup.CodeUsed, stepup.ErrExpired: stepup.CodeExpired, stepup.ErrMismatch: stepup.CodeMismatch,
		stepup.ErrReplay: stepup.CodeReplay, stepup.ErrOlder: stepup.CodeOlder,
	} {
		status, code := stepup.Status(cause)
		wantStatus := http.StatusGone
		if errors.Is(cause, stepup.ErrMismatch) {
			wantStatus = http.StatusForbidden
		}
		must(t, status == wantStatus && code == want, "%v maps to %d %s", cause, status, code)
	}
}

// @obligation AC-35
func TestConfirmationReplayFromAnotherTabRefused(t *testing.T) {
	r := newRig(t)
	first := r.call(stepup.KindSecret, `{"value":"a"}`, nil, r.signed(0))
	id := first.body["challenge"].(map[string]any)["id"].(string)
	record, _ := r.store.Challenge(context.Background(), id)
	token := r.confirm(stepup.Challenge{ID: id, Digest: record.Digest}, nil)
	headers := map[string]string{stepup.HeaderChallenge: id, stepup.HeaderConfirmation: token}
	other := r.call(stepup.KindSecret, `{"value":"evil"}`, headers, r.signed(0))
	if other.status != http.StatusForbidden || other.body["code"] != stepup.CodeMismatch {
		t.Fatalf("a second tab's other action got %d %v", other.status, other.body)
	}
	if done := r.call(stepup.KindSecret, `{"value":"a"}`, headers, r.signed(0)); done.status != http.StatusNoContent {
		t.Fatalf("the bound action was refused: %d %v", done.status, done.body)
	}
	back := r.call(stepup.KindSecret, `{"value":"a"}`, headers, r.signed(0))
	if back.status != http.StatusGone || back.body["code"] != stepup.CodeReplay {
		t.Fatalf("the back button replay got %d %v", back.status, back.body)
	}
	intruder := &stepup.Signed{Person: "egret#user-2", AuthTime: r.clock.Now(), AMR: []string{"webauthn"}}
	if got := r.call(stepup.KindSecret, `{"value":"a"}`, headers, intruder); got.status != http.StatusForbidden {
		t.Fatalf("another person's tab got %d", got.status)
	}
}

// @obligation AC-40
func TestAuditRecordsWithoutSecrets(t *testing.T) {
	r := newRig(t)
	body := `{"value":"sk_live_TOPSECRET"}`
	action := secretAction(body)
	c := r.challenge(action)
	token := r.confirm(c, nil)
	r.clock.advance(time.Second)
	err := r.gate.Redeem(context.Background(), c.ID, token, action)
	must(t, err == nil, "the redeem was refused: %v", err)
	_ = r.gate.Redeem(context.Background(), c.ID, token, action)
	must(t, len(r.audit) == 3, "want asked, confirmed and used records, got %v", r.audit)
	want := []string{stepup.OutcomeAsked, stepup.OutcomeConfirmed, stepup.CodeReplay}
	for i, record := range r.audit {
		must(t, record.Who == person && record.Target == target && record.Kind == stepup.KindSecret &&
			!record.At.IsZero() && record.Outcome == want[i], "record %d does not name who, what and when: %+v", i, record)
		written := fmt.Sprintf("%+v", record)
		for _, secret := range []string{"TOPSECRET", token, c.ID, action.BodyHash} {
			must(t, !strings.Contains(written, secret), "an audit record holds a secret value: %s", written)
		}
	}
	must(t, r.audit[1].Method == stepup.MethodPasskey, "the confirmed record names no method: %+v", r.audit[1])
}
