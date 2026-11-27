package testenv

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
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
