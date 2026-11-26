package testenv

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// @obligation UE-31
// @obligation AC-44
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE31HeldMessagesAreGroupedByDayAndDeletedAfterSevenDays(t *testing.T) {
	r := newRig(t)
	r.guard.Admit()
	r.deliver(mailConn, "a@example.org")
	r.deliver(mailConn, "b@example.org")
	r.now = r.now.Add(24 * time.Hour)
	r.deliver(mailConn, "c@example.org")
	days := r.guard.options.Store.Days()
	if len(days) != 2 || days[0] != (Day{Day: "2026-11-26", Count: 2}) || days[1] != (Day{Day: "2026-11-27", Count: 1}) {
		t.Fatalf("the days were %+v", days)
	}
	first := time.Date(2026, 11, 26, 9, 30, 0, 0, time.UTC)
	r.now = first.Add(Retention - time.Second)
	if removed := r.guard.Purge(); removed != 0 {
		t.Fatalf("a message one second short of 7 days was deleted (%d)", removed)
	}
	r.now = first.Add(Retention)
	if removed := r.guard.Purge(); removed != 2 {
		t.Fatalf("at exactly 7 days %d were deleted, want the first day's 2", removed)
	}
	if days := r.guard.options.Store.Days(); len(days) != 1 || days[0].Day != "2026-11-27" {
		t.Fatalf("the days after the purge were %+v", days)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "2026-11-26")); !os.IsNotExist(err) {
		t.Fatal("the emptied day folder stayed")
	}
	if _, err := os.Stat(filepath.Join(r.dir, stateFile)); err != nil {
		t.Fatalf("a purge removed the state file: %v", err)
	}
	r.now = r.now.Add(48 * time.Hour)
	if removed := r.guard.Purge(); removed != 1 {
		t.Fatalf("the second day was not deleted: %d", removed)
	}
}

// @obligation UE-31
// @obligation AC-44
func TestUE31SendItToMeDeliversOnlyToThePersonAndOnlyInsideTheReach(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	held := r.deliver(mailConn, stranger)
	if err := r.guard.SendToMe(held.HeldID, stranger, r.send); !errors.Is(err, ErrNotHeld) {
		t.Fatalf("sending to a person outside the reach gave %v", err)
	}
	if err := r.guard.SendToMe("nope", qa, r.send); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("an unknown message gave %v", err)
	}
	if err := r.guard.SendToMe("../x", qa, r.send); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("a path gave %v", err)
	}
	r.sent = nil
	failing := func(string, json.RawMessage) error { return errors.New("refused") }
	if err := r.guard.SendToMe(held.HeldID, qa, failing); err == nil {
		t.Fatal("a refused delivery gave no error")
	}
	if err := r.guard.SendToMe(held.HeldID, qa, r.send); err != nil || len(r.sent) != 1 ||
		r.sent[0] != qa {
		t.Fatalf("the message went to %v, %v", r.sent, err)
	}
	if err := r.guard.SendToMe(held.HeldID, qa, r.send); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("a message sent twice gave %v", err)
	}
}

// @obligation UE-31
func TestUE31OnlyCountsLeaveTheGuard(t *testing.T) {
	r := newRig(t)
	r.deliver(mailConn, stranger)
	last := r.counts[len(r.counts)-1]
	if last.HeldToday != 1 {
		t.Fatalf("the counts were %+v", last)
	}
	raw, _ := json.Marshal(last)
	for _, leak := range []string{"stranger", "example.org", mailConn, "refund"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the counts name %q: %s", leak, raw)
		}
	}
	if counts := r.guard.Counts(); counts.HeldToday != 1 {
		t.Fatalf("the counts now are %+v", counts)
	}
	r.now = r.now.Add(24 * time.Hour)
	if counts := r.guard.Counts(); counts.HeldToday != 0 {
		t.Fatalf("a new day still counts yesterday's held: %+v", counts)
	}
}

// @obligation UE-32
//
//nolint:gocyclo,gocognit // one scenario, read top to bottom
func TestUE32TheCeilingWarnsAtEightyPercentAllowsTheThousandthAndPausesUntilMidnight(t *testing.T) {
	r := newRig(t)
	for run := 1; run <= 1000; run++ {
		admission := r.guard.Admit()
		if !admission.Allowed {
			t.Fatalf("run %d was refused", run)
		}
		if want := run >= 800 && run < 1000; admission.Warning != want {
			t.Fatalf("run %d warning was %v, want %v", run, admission.Warning, want)
		}
		if run == 799 && admission.State != StateOK || run == 800 && admission.State != StateWarning ||
			run == 1000 && admission.State != StatePaused {
			t.Fatalf("run %d state was %q", run, admission.State)
		}
	}
	if !strings.Contains(r.logs.String(), "80 percent") || strings.Count(r.logs.String(), "80 percent") != 1 {
		t.Fatalf("the warning was logged %d times: %s", strings.Count(r.logs.String(), "80 percent"), r.logs.String())
	}
	refused := r.guard.Admit()
	if refused.Allowed || refused.State != StatePaused || refused.Runs != 1000 ||
		!refused.ResumesAt.Equal(time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the 1001st run was %+v", refused)
	}
	r.now = time.Date(2026, 11, 26, 23, 59, 59, 0, time.UTC)
	if r.guard.Admit().Allowed {
		t.Fatal("a run one second before midnight was allowed")
	}
	r.now = time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	if admission := r.guard.Admit(); !admission.Allowed || admission.Runs != 1 {
		t.Fatalf("the first run of the new day was %+v", admission)
	}
}

// @obligation UE-32
func TestUE32ACeilingBelowAThousandCountsAndARestartKeepsTheDay(t *testing.T) {
	r := newRig(t)
	r.view.MaxRuns = 10
	for run := 1; run <= 10; run++ {
		admission := r.guard.Admit()
		if !admission.Allowed || admission.Warning != (run >= 8 && run < 10) {
			t.Fatalf("run %d of 10 was %+v", run, admission)
		}
	}
	r.start()
	if r.guard.Admit().Allowed {
		t.Fatal("a restart gave the day's runs back")
	}
	r.view.MaxRuns = 0
	r.open = false
	if admission := r.guard.Admit(); admission.Ceiling != MaxRunsPerDay || !admission.Allowed {
		t.Fatalf("a closed feed ceiling was %+v", admission)
	}
	r.view.MaxRuns = 5000
	r.open = true
	if got := r.guard.Counts().Ceiling; got != MaxRunsPerDay {
		t.Fatalf("a ceiling of 5000 was %d", got)
	}
}

// @obligation UE-32
func TestUE32RealCopySystemsKeepMetadataOnlyLogs(t *testing.T) {
	r := newRig(t)
	line := map[string]any{
		"at": "2026-11-26T09:30:00Z", "host": "copy.example.test:8443", "tool": "crm/read", "status": 200, "bytes": 12,
		"body": "a real customer", "input": map[string]any{"email": "real@customer.test"},
	}
	kept := r.guard.Redact("copy.example.test:8443", line)
	if _, leaked := kept["body"]; leaked || kept["status"] != 200 || len(kept) != 5 {
		t.Fatalf("a real_copy log line kept %+v", kept)
	}
	if whole := r.guard.Redact("sandbox.example.test", line); len(whole) != len(line) {
		t.Fatalf("a test-data system log line kept %+v", whole)
	}
	if unlisted := r.guard.Redact("elsewhere.example.org", line); len(unlisted) != 5 {
		t.Fatalf("an unlisted host log line kept %+v", unlisted)
	}
}

// @obligation UE-34
// @obligation AC-47
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE34TheFirstMessageOfANewConnectionIsHeldUntilAPersonChecksOne(t *testing.T) {
	r := newRig(t)
	first := r.deliver(mailConn, qa)
	if first.Outcome != OutcomeHeld || first.Reason != CodeFirstContactHeld {
		t.Fatalf("the first message was %+v", first)
	}
	if second := r.deliver(mailConn, qa); second.Reason != ReasonFirstContact {
		t.Fatalf("the second message before a check was %+v", second)
	}
	counts := r.guard.Counts()
	id := r.guard.options.Store.ConnectionID(mailConn)
	if counts.FirstContact[id] != 2 || len(counts.FirstContact) != 1 || strings.Contains(id, "mail") || len(id) != 16 {
		t.Fatalf("the first-contact counts were %+v for %q", counts.FirstContact, id)
	}
	if err := r.guard.SendToMe(first.HeldID, qa, r.send); err != nil {
		t.Fatal(err)
	}
	if next := r.deliver(mailConn, qa); next.Outcome != OutcomeDelivered {
		t.Fatalf("the next message after the check was %+v", next)
	}
	if outside := r.deliver(mailConn, stranger); outside.Reason != ReasonOutsideReach {
		t.Fatalf("a stranger after the check was %+v", outside)
	}
	if other := r.deliver("second-mail", qa); other.Reason != ReasonFirstContact {
		t.Fatalf("another new connection was %+v", other)
	}
	if got := r.guard.Counts().FirstContact; got[id] != 1 || len(got) != 2 {
		t.Fatalf("the counts after the check were %+v", got)
	}
}

// @obligation UE-34
// @obligation AC-47
func TestUE34ACheckedConnectionStaysCheckedAfterARestartAndCountsNameNoConnector(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	r.start()
	if decision := r.deliver(mailConn, qa); decision.Outcome != OutcomeDelivered {
		t.Fatalf("a checked connection after a restart was %+v", decision)
	}
	r.deliver("never-checked", qa)
	raw, _ := json.Marshal(r.guard.Counts())
	if strings.Contains(string(raw), "never-checked") || !strings.Contains(string(raw), "first_contact") {
		t.Fatalf("the counts were %s", raw)
	}
}

// @obligation UE-30
func TestRecipientsOfReadsToCcAndBcc(t *testing.T) {
	input := map[string]any{
		"to": []any{"B@x.test", " a@x.test", 5}, "cc": "c@x.test", "bcc": []string{"a@x.test"}, "subject": "s",
	}
	got := RecipientsOf(input)
	if strings.Join(got, ",") != "a@x.test,b@x.test,c@x.test" {
		t.Fatalf("the recipients were %v", got)
	}
	if len(RecipientsOf("not an object")) != 0 {
		t.Fatal("recipients were read out of text")
	}
}

// @obligation UE-31
func TestStoreErrorsAreRefusedNotPanics(t *testing.T) {
	r := newRig(t)
	store := r.guard.options.Store
	if err := store.Delete("nope"); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("deleting an unknown message gave %v", err)
	}
	held := r.deliver(mailConn, stranger)
	if err := os.WriteFile(filepath.Join(r.dir, "2026-11-26", held.HeldID+".held"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(held.HeldID); !errors.Is(err, ErrSealed) {
		t.Fatalf("a short file gave %v", err)
	}
	if len(store.List()) != 0 {
		t.Fatal("a file that does not open was listed")
	}
	if err := os.WriteFile(filepath.Join(r.dir, "2026-11-26", "garbage.held"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if removed := store.Purge(); removed != 1 {
		t.Fatalf("a file that does not read was kept: %d", removed)
	}
	if _, err := New(Options{}); err == nil {
		t.Fatal("a guard with no options was made")
	}
	if err := os.WriteFile(filepath.Join(r.dir, "plain"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(filepath.Join(r.dir, "plain", "x"), secretKey(), r.guard.options.Clock); err == nil {
		t.Fatal("a store under a file was made")
	}
}
