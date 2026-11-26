package testenv

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

const (
	staging  = "staging"
	mailConn = "company-mail"
	qa       = "qa@gmail.com"
	boss     = "boss@company.test"
	stranger = "stranger@example.org"
)

func secretKey() []byte { return bytes.Repeat([]byte{7}, 32) }

// rig is one guard over a folder, a movable clock and a movable view.
type rig struct {
	t      *testing.T
	dir    string
	now    time.Time
	view   View
	open   bool
	member map[string]bool
	counts []policyfeed.EnvCounts
	guard  *Guard
	sent   []string
	logs   *bytes.Buffer
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		t: t, dir: t.TempDir(), now: time.Date(2026, 11, 26, 9, 30, 0, 0, time.UTC), open: true, logs: &bytes.Buffer{},
		view: View{
			Environment: staging, People: []string{qa}, Domains: []string{"example.test"}, MaxRuns: 1000,
			Systems: []System{{Host: "sandbox.example.test"}, {Host: "copy.example.test:8443", RealCopy: true}},
		},
		member: map[string]bool{boss: true},
	}
	r.start()
	return r
}

// start makes the guard anew over the same folder, as a restarted guard.
func (r *rig) start() {
	r.t.Helper()
	store, err := NewStore(r.dir, secretKey(), func() time.Time { return r.now })
	if err != nil {
		r.t.Fatal(err)
	}
	r.guard, err = New(Options{
		Environment: staging, Clock: func() time.Time { return r.now }, Store: store,
		View: func() (View, bool) {
			if !r.open {
				return View{}, false
			}
			return r.view, true
		},
		Member: func(address string) bool { return r.member[address] },
		Counts: func(c policyfeed.EnvCounts) error { r.counts = append(r.counts, c); return nil },
		Logger: slog.New(slog.NewTextHandler(r.logs, nil)),
	})
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) deliver(connection string, recipients ...string) Decision {
	r.t.Helper()
	decision, err := r.guard.Deliver(connection, recipients, json.RawMessage(`{"body":"the secret refund text"}`))
	if err != nil {
		r.t.Fatal(err)
	}
	return decision
}

// checked makes the connection one a person has checked: its first message is held and sent to a person.
func (r *rig) checked(connection string) {
	r.t.Helper()
	first := r.deliver(connection, qa)
	if first.Reason != ReasonFirstContact {
		r.t.Fatalf("the first message was %+v", first)
	}
	if err := r.guard.SendToMe(first.HeldID, qa, r.send); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) send(recipient string, _ json.RawMessage) error {
	r.sent = append(r.sent, recipient)
	return nil
}

// @obligation UE-30
func TestUE30ReachIsThePeopleDocumentListedDomainsAndMembers(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	for name, address := range map[string]string{
		"a person of the people document": "QA@gmail.com", "an address of a listed domain": "anyone@example.test",
		"a signed-in company member": boss,
	} {
		if decision := r.deliver(mailConn, address); decision.Outcome != OutcomeDelivered {
			t.Errorf("%s was %+v", name, decision)
		}
	}
	for name, address := range map[string]string{
		"a stranger": stranger, "a subdomain of a listed domain": "x@mail.example.test", "no address": "",
	} {
		decision := r.deliver(mailConn, address)
		if decision.Outcome != OutcomeHeld || decision.Reason != ReasonOutsideReach {
			t.Errorf("%s was %+v", name, decision)
		}
	}
	if decision := r.deliver(mailConn, qa, stranger); decision.Outcome != OutcomeHeld {
		t.Errorf("a message with one stranger among its recipients was %+v", decision)
	}
}

// @obligation UE-30
func TestUE30AWholePublicWebmailDomainIsRefusedAndASingleAddressIsNot(t *testing.T) {
	r := newRig(t)
	r.view.Domains = []string{"gmail.com"}
	r.checked(mailConn)
	if decision := r.deliver(mailConn, "anyone@gmail.com"); decision.Outcome != OutcomeHeld {
		t.Fatalf("a whole webmail domain reached %+v", decision)
	}
	if decision := r.deliver(mailConn, qa); decision.Outcome != OutcomeDelivered {
		t.Fatalf("a single listed webmail address was %+v", decision)
	}
}

// @obligation UE-30
func TestUE30ReplacingThePeopleDocumentHoldsTheOldPersonAndNoDocumentHoldsEveryName(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	r.view.People = []string{"new@gmail.com"}
	if decision := r.deliver(mailConn, qa); decision.Outcome != OutcomeHeld {
		t.Fatalf("a person the replaced document dropped was %+v", decision)
	}
	if decision := r.deliver(mailConn, "new@gmail.com"); decision.Outcome != OutcomeDelivered {
		t.Fatalf("a person of the new document was %+v", decision)
	}
	r.view.People = nil
	if decision := r.deliver(mailConn, "new@gmail.com"); decision.Outcome != OutcomeHeld {
		t.Fatalf("a named person with no people document was %+v", decision)
	}
	if decision := r.deliver(mailConn, "anyone@example.test"); decision.Outcome != OutcomeDelivered {
		t.Fatalf("a listed domain with no people document was %+v", decision)
	}
}

// @obligation UE-30
func TestUE30AClosedFeedReachesNoNamedPersonDomainOrSystem(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	r.open = false
	for _, address := range []string{qa, "anyone@example.test"} {
		if decision := r.deliver(mailConn, address); decision.Outcome != OutcomeHeld {
			t.Errorf("%s was %+v with the feed closed", address, decision)
		}
	}
	if decision := r.deliver(mailConn, boss); decision.Outcome != OutcomeDelivered {
		t.Errorf("a signed-in member was %+v with the feed closed", decision)
	}
	if _, listed := r.guard.System("sandbox.example.test"); listed {
		t.Error("a system was listed with the feed closed")
	}
}

// @obligation UE-30
func TestUE30ListedSystemsMayBeCalledAndOthersMayNot(t *testing.T) {
	r := newRig(t)
	if system, listed := r.guard.System("SANDBOX.example.test"); !listed || system.RealCopy {
		t.Fatalf("the listed system was %+v %v", system, listed)
	}
	if system, listed := r.guard.System("copy.example.test:8443"); !listed || !system.RealCopy {
		t.Fatalf("the real_copy system was %+v %v", system, listed)
	}
	if _, listed := r.guard.System("elsewhere.example.org"); listed {
		t.Fatal("an unlisted system was listed")
	}
}

// @obligation UE-30
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE30ViewOfReadsTheReachOutOfAVerifiedFeed(t *testing.T) {
	ceiling := int64(300)
	verified := policyfeed.Verified{
		Policy: contract.TrustPolicy{
			Limits: &contract.TrustPolicyLimits{MaxRunsPerDay: &ceiling},
			Calls: []contract.TrustPolicyCallsItem{
				{CallerEnvironment: staging, CalleeEnvironment: "desk", Entries: []string{"refund"}},
				{CallerEnvironment: "desk", CalleeEnvironment: staging, Entries: []string{"x"}},
			},
			Environments: map[string]contract.TrustPolicyEnvironmentsValue{
				staging: {MaxRunsPerDay: 5000, Reach: contract.TrustPolicyEnvironmentsValueReach{
					Domains: []string{"Example.Test"}, Systems: []contract.TrustPolicyEnvironmentsValueReachSystemsItem{
						{Host: "Sandbox.Example.Test", Data: "real_copy"}, {Host: "b.example.test", Data: "test"},
					},
				}},
				"lone": {},
			},
		},
		People: map[string][]string{staging: {"QA@Example.Test"}},
	}
	view, ok := ViewOf(verified, staging)
	if !ok || view.MaxRuns != 300 || view.People[0] != "qa@example.test" || view.Domains[0] != "example.test" ||
		len(view.Systems) != 2 || !view.Systems[0].RealCopy || view.Systems[1].RealCopy || len(view.Calls) != 1 {
		t.Fatalf("the view was %+v %v", view, ok)
	}
	if lone, _ := ViewOf(verified, "lone"); lone.MaxRuns != 300 {
		t.Fatalf("an environment with no ceiling got %d, want the plan's 300", lone.MaxRuns)
	}
	if _, ok := ViewOf(verified, "production"); ok {
		t.Fatal("an environment the policy does not hold had a view")
	}
	verified.Policy.Limits = nil
	if lone, _ := ViewOf(verified, "lone"); lone.MaxRuns != MaxRunsPerDay {
		t.Fatalf("an environment with no ceiling and no plan got %d", lone.MaxRuns)
	}
	if view, _ := ViewOf(verified, staging); view.MaxRuns != MaxRunsPerDay {
		t.Fatalf("a ceiling over 1000 got %d", view.MaxRuns)
	}
}

// @obligation UE-31
// @obligation AC-44
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE31AHeldMessageIsEncryptedAtRestAndOpensOnlyUnderTheSealingSecret(t *testing.T) {
	r := newRig(t)
	held := r.deliver(mailConn, stranger)
	files, _ := filepath.Glob(filepath.Join(r.dir, "*", "*.held"))
	if len(files) != 1 {
		t.Fatalf("%d files were kept", len(files))
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, plain := range []string{stranger, "secret refund text", mailConn} {
		if bytes.Contains(raw, []byte(plain)) {
			t.Fatalf("the held file holds %q in the clear", plain)
		}
	}
	info, _ := os.Stat(files[0])
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the held file is mode %v", info.Mode().Perm())
	}
	other, err := NewStore(r.dir, bytes.Repeat([]byte{9}, 32), func() time.Time { return r.now })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Get(held.HeldID); !errors.Is(err, ErrSealed) {
		t.Fatalf("another secret opened the message: %v", err)
	}
	if opened, err := r.guard.options.Store.Get(held.HeldID); err != nil || opened.Recipients[0] != stranger {
		t.Fatalf("the sealing secret did not open it: %v", err)
	}
	if _, err := NewStore(r.dir, nil, r.guard.options.Clock); !errors.Is(err, ErrNoKey) {
		t.Fatalf("a store with no secret gave %v", err)
	}
}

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

// @obligation UE-31
func TestAMessageWithNoRecipientIsHeldAndAFailingStoreOrCountsFileIsReported(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	if decision := r.deliver(mailConn); decision.Reason != ReasonOutsideReach {
		t.Fatalf("a message with no recipient was %+v", decision)
	}
	if err := os.RemoveAll(r.dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.dir, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.guard.Deliver(mailConn, []string{stranger}, nil); err == nil {
		t.Fatal("a message that could not be kept gave no error")
	}
	if _, err := r.guard.Deliver("other", []string{qa}, json.RawMessage(`{`)); err == nil {
		t.Fatal("a message that does not encode gave no error")
	}
}

// @obligation UE-31
func TestACountsFileThatCannotBeWrittenIsLoggedAndNeverRefusesAMessage(t *testing.T) {
	r := newRig(t)
	store := r.guard.options.Store
	var logs bytes.Buffer
	guard, err := New(Options{
		Environment: staging, Clock: r.guard.options.Clock, Store: store, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
		View:   func() (View, bool) { return r.view, true },
		Counts: func(policyfeed.EnvCounts) error { return errors.New("disk full") },
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision, err := guard.Deliver(mailConn, []string{qa}, nil); err != nil || decision.Outcome != OutcomeHeld {
		t.Fatalf("a message with no counts file was %+v, %v", decision, err)
	}
	if !strings.Contains(logs.String(), "counts file was not written") {
		t.Fatalf("the failure was not logged: %s", logs.String())
	}
	quiet, err := New(Options{
		Environment: staging, Clock: r.guard.options.Clock, Store: store,
		View: func() (View, bool) { return r.view, true },
	})
	if err != nil || quiet.options.Logger == nil {
		t.Fatalf("a guard with no logger or counts sink gave %v", err)
	}
	quiet.publish()
	if quiet.options.Member != nil {
		t.Fatal("a member predicate appeared from nowhere")
	}
	if decision, _ := quiet.Deliver(mailConn, []string{boss}, nil); decision.Reason != ReasonOutsideReach {
		t.Fatalf("a member with no member predicate was %+v", decision)
	}
}

// @obligation UE-31
func TestAHeldFileThatVanishedOrCannotBeReadIsRefused(t *testing.T) {
	r := newRig(t)
	store := r.guard.options.Store
	held := r.deliver(mailConn, stranger)
	path := filepath.Join(r.dir, "2026-11-26", held.HeldID+".held")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(held.HeldID); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("a folder where the file was gave %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	valid := Held{Connection: "x"}
	id, err := store.Put(valid)
	if err != nil {
		t.Fatal(err)
	}
	sealed := store.aead.Seal( //nolint:gosec // a fixed nonce for a message broken on purpose
		make([]byte, store.aead.NonceSize()), make([]byte, store.aead.NonceSize()), []byte("{"), []byte(id))
	if err := os.WriteFile(filepath.Join(r.dir, "2026-11-26", id+".held"), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(id); !errors.Is(err, ErrSealed) {
		t.Fatalf("a message that opens to nonsense gave %v", err)
	}
}

// @obligation UE-31
// TestUE31TheReferenceAStepIsToldNeverReleasesTheHeldMessage proves the name a step is given for its held message is
// stable, differs from the id, differs per message and finds no held message when asked for one.
func TestUE31TheReferenceAStepIsToldNeverReleasesTheHeldMessage(t *testing.T) {
	r := newRig(t)
	first, second := r.deliver(mailConn, stranger), r.deliver(mailConn, stranger)
	store := r.guard.options.Store
	reference := store.Reference(first.HeldID)
	stable := reference == store.Reference(first.HeldID)
	if reference == first.HeldID || strings.Contains(reference, first.HeldID) || !stable ||
		reference == store.Reference(second.HeldID) {
		t.Fatalf("the reference %q is not an opaque, stable name of %q", reference, first.HeldID)
	}
	if _, err := store.Get(reference); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("the reference opened a held message: %v", err)
	}
}
