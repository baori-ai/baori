package framewire

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	"github.com/baori-ai/baori/runtime/internal/testenv"
)

// memoryKeyText is a memory key of 32 bytes as 64 hex digits, the guard's sealing secret.
const qaAddress = "qa@gmail.com"

const memoryKeyText = "0707070707070707070707070707070707070707070707070707070707070707"

// mailbox is the mail seam under the wrapper: it counts what it really sends.
type mailbox struct{ sent []map[string]any }

func (*mailbox) Handles(connections.Tool) bool    { return true }
func (*mailbox) Expresses(connections.Tool) error { return nil }
func (m *mailbox) Run(_ context.Context, _ connections.Tool, input any) (any, error) {
	m.sent = append(m.sent, input.(map[string]any))
	return map[string]any{"id": "<real>", "sent": true}, nil
}

// testEnvRig is a test environment guard over a policy feed that lists qa@gmail.com and example.test, with at most
// two runs a day.
type testEnvRig struct {
	t    *testing.T
	env  *TestEnv
	box  *mailbox
	wrap interface {
		Run(context.Context, connections.Tool, any) (any, error)
	}
	feedAt string
	counts string
	key    signer
}

func newTestEnvRig(t *testing.T, environment string) *testEnvRig {
	t.Helper()
	dir := t.TempDir()
	r := &testEnvRig{
		t: t, box: &mailbox{}, key: newSigner(t), feedAt: filepath.Join(dir, "policy-feed.json"),
		counts: filepath.Join(dir, "counts.json"),
	}
	r.writeFeed(feedSpec{
		environment: environment, sequence: 1, feedSeq: 1, people: []string{qaAddress}, domains: []string{"example.test"},
		runs: 2,
	})
	in := inputs(t, settings{
		PolicyFeedPath: r.feedAt, GuardCounts: r.counts, HeldFolder: filepath.Join(dir, "held"),
		PeersEnvironment: calleeEnv, "BAORI_MEMORY_KEY": memoryKeyText,
	})
	in.Logger = slog.New(slog.DiscardHandler)
	env, err := NewTestEnv(in, func(address string) bool { return address == "boss@company.test" })
	if err != nil || env == nil {
		t.Fatalf("the test environment gave %v %v", env, err)
	}
	r.env, r.wrap = env, env.Wrap(r.box)
	return r
}

func (r *testEnvRig) writeFeed(spec feedSpec) {
	r.t.Helper()
	if err := policyfeed.Write(r.feedAt, feed(r.t, r.key, spec)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *testEnvRig) send(to string) map[string]any {
	r.t.Helper()
	out, err := r.wrap.Run(context.Background(), connections.Tool{Connection: mailConnection},
		map[string]any{"to": []any{to}, "subject": "hello", "body": "text"})
	if err != nil {
		r.t.Fatal(err)
	}
	return out.(map[string]any)
}

func (r *testEnvRig) check() {
	r.t.Helper()
	first := r.send(qaAddress)
	id := strings.TrimSuffix(strings.TrimPrefix(first["id"].(string), "<held-"), "@held.invalid>")
	if err := r.env.Guard().SendToMe(id, qaAddress, func(string, json.RawMessage) error { return nil }); err != nil {
		r.t.Fatal(err)
	}
}

// @obligation UE-33
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE33TheReachCeilingAndFirstContactWrapOutboundDelivery(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	if held := r.send(qaAddress); held["held"] != true || len(r.box.sent) != 0 {
		t.Fatalf("the first message of a new connection was %+v and %d sent", held, len(r.box.sent))
	}
	r.check()
	if sent := r.send(qaAddress); sent["sent"] != true || len(r.box.sent) != 1 {
		t.Fatalf("a message to a person of the people document was %+v", sent)
	}
	if held := r.send("stranger@example.org"); held["held"] != true || len(r.box.sent) != 1 {
		t.Fatalf("a message outside the reach was %+v", held)
	}
	if sent := r.send("boss@company.test"); sent["sent"] != true {
		t.Fatalf("a message to a signed-in member was %+v", sent)
	}
	if err := r.env.AdmitRun(); err != nil {
		t.Fatal(err)
	}
	if err := r.env.AdmitRun(); err != nil {
		t.Fatal(err)
	}
	err := r.env.AdmitRun()
	if !errors.Is(err, testenv.ErrPaused) || !strings.Contains(err.Error(), "midnight") {
		t.Fatalf("the run past the ceiling gave %v", err)
	}
}

// @obligation UE-34
// @obligation AC-47
//
//nolint:gocyclo // one scenario, read top to bottom
func TestUE34TheCountsFileHoldsOnlyCountsAndAnOpaqueConnection(t *testing.T) {
	r := newTestEnvRig(t, calleeEnv)
	r.send(qaAddress)
	info, err := os.Stat(r.counts)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the counts file was %v %v", info, err)
	}
	counts, err := policyfeed.ReadCounts(r.counts)
	if err != nil {
		t.Fatal(err)
	}
	own := counts.Environments[calleeEnv]
	if own.HeldToday != 1 || len(own.FirstContact) != 1 {
		t.Fatalf("the counts were %+v", own)
	}
	raw, _ := os.ReadFile(r.counts)
	for _, leak := range []string{qaAddress, "company-mail", "hello"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the counts file names %q: %s", leak, raw)
		}
	}
	for id := range own.FirstContact {
		if testenv.CodeFirstContactHeld != "first-contact-held" || strings.Contains(id, "mail") {
			t.Fatalf("the connection id was %q", id)
		}
	}
}

// @obligation UE-33
func TestUE33AProductionRuntimeIsLeftAloneAndAClosedFeedFailsClosed(t *testing.T) {
	r := newTestEnvRig(t, "another-environment")
	if sent := r.send("stranger@example.org"); sent["sent"] != true || len(r.box.sent) != 1 {
		t.Fatalf("a runtime the policy does not hold as a test environment was held: %+v", sent)
	}
	if err := r.env.AdmitRun(); err != nil {
		t.Fatal(err)
	}
	if err := r.env.AdmitRun(); err != nil {
		t.Fatal(err)
	}
	if err := r.env.AdmitRun(); err != nil {
		t.Fatalf("a runtime that is not a test environment was paused: %v", err)
	}
	if err := os.Remove(r.feedAt); err != nil {
		t.Fatal(err)
	}
	if held := r.send(qaAddress); held["held"] != true || len(r.box.sent) != 1 {
		t.Fatalf("with the feed gone a message was %+v", held)
	}
}

// @obligation UE-33
//
//nolint:gocyclo,gocognit,funlen // one scenario, read top to bottom
func TestUE33TheWrapperAndTheSettingsHandleWhatIsNotSet(t *testing.T) {
	var none *TestEnv
	box := &mailbox{}
	if none.Wrap(box) != box || none.Guard() != nil || none.AdmitRun() != nil {
		t.Fatal("no test environment changed the mail seam")
	}
	r := newTestEnvRig(t, calleeEnv)
	if r.env.Wrap(nil) != nil {
		t.Fatal("a missing seam was wrapped")
	}
	if !r.wrap.(interface {
		Handles(connections.Tool) bool
		Expresses(connections.Tool) error
	}).Handles(connections.Tool{}) {
		t.Fatal("the wrapper does not handle what its seam handles")
	}
	if _, err := r.wrap.Run(context.Background(), connections.Tool{Connection: "c"},
		map[string]any{"to": qaAddress, "bad": make(chan int)}); err == nil {
		t.Fatal("a message that cannot be kept was sent")
	}
	if env, err := NewTestEnv(inputs(t, settings{}), nil); env != nil || err != nil {
		t.Fatalf("no setting gave %v %v", env, err)
	}
	dir := t.TempDir()
	for name, s := range map[string]settings{
		"no feed":        {HeldFolder: dir, PeersEnvironment: calleeEnv},
		"no environment": {HeldFolder: dir, PolicyFeedPath: filepath.Join(dir, "f")},
		"no secret":      {HeldFolder: dir, PolicyFeedPath: filepath.Join(dir, "f"), PeersEnvironment: calleeEnv},
		"a folder that cannot be made": {
			HeldFolder: filepath.Join(dir, "plain", "x"), PolicyFeedPath: filepath.Join(dir, "f"),
			PeersEnvironment: calleeEnv, "BAORI_MEMORY_KEY": memoryKeyText,
		},
	} {
		if name == "a folder that cannot be made" {
			if err := os.WriteFile(filepath.Join(dir, "plain"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if env, err := NewTestEnv(inputs(t, s), nil); env != nil || err == nil {
			t.Errorf("%s gave %v %v", name, env, err)
		}
	}
	if countsSink("", calleeEnv, at) != nil {
		t.Fatal("no counts file setting gave a sink")
	}
}
