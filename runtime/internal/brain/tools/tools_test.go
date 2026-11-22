package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/brain/rules"
	"github.com/baori-ai/baori/runtime/internal/brain/tools"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

func noon() time.Time {
	return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
}

type rig struct {
	registry *builtin.Registry
	table    *picturetable.Table
	said     []string
	now      time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, tx, q := s.TableParts()
	r := &rig{registry: builtin.New(), now: noon()}
	now := func() time.Time { return r.now }
	var n int
	table := picturetable.New(picturetable.Dialect{DB: db, Tx: tx, Q: q}, braintest.Settings(), now,
		func() string { n++; return "id-" + strconv.Itoa(n) })
	r.table = table
	deps := tools.Deps{
		Picture: table, Stuck: rules.Stuck{Picture: table, Flags: table, Now: now}, Now: now,
		Emit: func(_ context.Context, _, name string, _ map[string]any) { r.said = append(r.said, name) },
	}
	if err = tools.Register(r.registry, deps); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) call(t *testing.T, tenant, agent, name, input string) (map[string]any, error) {
	t.Helper()
	ctx := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: agent, Run: "run-1"})
	for _, tool := range r.registry.Tools() {
		if tool.Name != name {
			continue
		}
		answer, err := r.registry.Call(ctx, tool, json.RawMessage(input))
		if err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(answer)
		var out map[string]any
		if err = json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out, nil
	}
	t.Fatalf("no tool %s", name)
	return nil, nil
}

const (
	accessRead = "read"
	happening  = `{"tool":"stripe","sourceId":"evt_1","at":"2026-11-16T12:00:00Z",` +
		`"from":{"kind":"tool","name":"stripe"},"what":"signed-up","handler":"intake","touches":[{"kind":"signup",` +
		`"keys":[{"tool":"stripe","name":"customer","value":"cus_1","personal":false}],` +
		`"holder":{"kind":"agent","name":"onboarding"}}]}`
)

// @obligation AC-99
// TestPictureToolsOnTheBuiltInConnection registers the six tools on the baori connection with intake alone holding a
// write tool, and offers watch no way to file.
func TestPictureToolsOnTheBuiltInConnection(t *testing.T) {
	r := newRig(t)
	access := map[string]string{}
	for _, tool := range r.registry.Tools() {
		access[tool.Name] = tool.Access
		if tool.Connection != builtin.Connection || tool.Hash == "" {
			t.Errorf("the tool %s is not on the baori connection: %+v", tool.Name, tool)
		}
	}
	want := map[string]string{
		"picture.take": accessRead, "picture.file": "write", "picture.read": accessRead, "picture.stuck": accessRead,
		"picture.unhandled": accessRead, "picture.measures": accessRead,
	}
	for name, kind := range want {
		if access[name] != kind {
			t.Errorf("%s is %q, want %q", name, access[name], kind)
		}
	}
	if _, err := r.call(t, "acme", "watch", "picture.file", happening); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("watch filing gave %v", err)
	}
	if _, err := r.call(t, "acme", "brief", "picture.take", `{}`); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("brief taking gave %v", err)
	}
	if _, err := r.call(t, "acme", "desk", "picture.measures", `{}`); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("a customer agent reading gave %v", err)
	}
}

// @obligation AC-99
// TestIntakeFilesAndWatchReadsThroughTheTools files through picture.file as intake, then reads, lists stuck things,
// counts unhandled happenings and measures as watch, each scoped to its tenant.
func TestIntakeFilesAndWatchReadsThroughTheTools(t *testing.T) {
	r := newRig(t)
	filed, err := r.call(t, "acme", "intake", "picture.file", happening)
	if err != nil || filed["created"] != float64(1) || filed["duplicate"] != false {
		t.Fatalf("filing gave %v %v", filed, err)
	}
	again, _ := r.call(t, "acme", "intake", "picture.file", happening)
	if again["duplicate"] != true || len(r.said) != 1 || r.said[0] != "picture.filed" {
		t.Fatalf("a repeat gave %v, events %v", again, r.said)
	}
	id := filed["things"].([]any)[0].(string)
	read, err := r.call(t, "acme", "watch", "picture.read", `{"id":"`+id+`"}`)
	if err != nil || len(read["things"].([]any)) != 1 {
		t.Fatalf("reading one gave %v %v", read, err)
	}
	listed, _ := r.call(t, "acme", "brief", "picture.read", `{"group":"customers","state":"new"}`)
	if len(listed["things"].([]any)) != 1 {
		t.Fatalf("listing gave %v", listed)
	}
	watchesTheProblems(t, r)
}

func readsNothingElsewhere(t *testing.T, r *rig) {
	t.Helper()
	missing, _ := r.call(t, "acme", "watch", "picture.read", `{"id":"none"}`)
	elsewhere, _ := r.call(t, "globex", "watch", "picture.read", `{}`)
	if len(missing["things"].([]any)) != 0 || len(elsewhere["things"].([]any)) != 0 {
		t.Fatalf("a missing thing or another tenant gave %v %v", missing, elsewhere)
	}
}

func watchesTheProblems(t *testing.T, r *rig) {
	t.Helper()
	readsNothingElsewhere(t, r)
	r.now = noon().Add(8 * 24 * time.Hour)
	stuck, _ := r.call(t, "acme", "watch", "picture.stuck", `{}`)
	items := stuck["stuck"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["days"] != float64(8) || items[0].(map[string]any)["new"] != true {
		t.Fatalf("stuck gave %v", stuck)
	}
	second, _ := r.call(t, "acme", "watch", "picture.stuck", `{}`)
	if second["stuck"].([]any)[0].(map[string]any)["new"] != false {
		t.Fatalf("a second scan flagged again: %v", second)
	}
	measures, _ := r.call(t, "acme", "brief", "picture.measures", `{}`)
	if measures["stuck"] != float64(1) || measures["byGroup"].(map[string]any)["customers"] != float64(1) {
		t.Fatalf("measures gave %v", measures)
	}
	empty, _ := r.call(t, "globex", "brief", "picture.measures", `{}`)
	none, _ := r.call(t, "acme", "watch", "picture.unhandled", `{}`)
	if empty["queued"] != float64(0) || none["total"] != float64(0) {
		t.Fatalf("empty measures gave %v and unhandled %v", empty, none)
	}
}

// @obligation AC-99
// TestTakeGivesQueuedHappeningsInPages takes a page of what is queued, and refuses an input the tool does not take.
func TestTakeGivesQueuedHappeningsInPages(t *testing.T) {
	r := newRig(t)
	for _, input := range []string{`{"limit":"x"}`, `[`} {
		if _, err := r.call(t, "acme", "intake", "picture.take", input); err == nil {
			t.Errorf("the input %s was taken", input)
		}
	}
	if _, err := r.call(t, "acme", "intake", "picture.file", `{"tool":3}`); err == nil {
		t.Error("a happening that is not one was filed")
	}
	if _, err := r.call(t, "acme", "intake", "picture.read", `{"limit":"x"}`); err == nil {
		t.Error("a read input that is not one was read")
	}
	page, err := r.call(t, "acme", "intake", "picture.take", ``)
	if err != nil || len(page["happenings"].([]any)) != 0 || page["next"] != "" {
		t.Fatalf("an empty queue gave %v %v", page, err)
	}
	unknown := `{"tool":"stripe","sourceId":"s","what":"x","touches":[{"kind":"lead","keys":[]}]}`
	if _, err = r.call(t, "acme", "intake", "picture.file", unknown); !errors.Is(err, brain.ErrUnknownKind) {
		t.Errorf("an unknown kind gave %v", err)
	}
}

type failingPicture struct{ brain.Picture }

func (failingPicture) Take(context.Context, string, string, int) ([]brain.Happening, string, error) {
	return nil, "", errors.New("down")
}

func (failingPicture) Things(context.Context, string, brain.Query) ([]brain.Thing, string, error) {
	return nil, "", errors.New("down")
}

func (failingPicture) Stuck(context.Context, string, time.Time) ([]brain.Stuck, error) {
	return nil, errors.New("down")
}

func (failingPicture) Unhandled(context.Context, string) ([]brain.Unhandled, error) {
	return nil, errors.New("down")
}

func (failingPicture) Measures(context.Context, string, time.Time) (brain.Measures, error) {
	return brain.Measures{}, errors.New("down")
}

type failingScan struct{}

func (failingScan) Scan(context.Context, string) ([]brain.Stuck, error) {
	return nil, errors.New("down")
}

// @obligation AC-99
// TestTheToolsReportAPictureThatFailsAndRunWithoutAnEmitterOrScanner registers the tools over a picture that fails, a
// stuck rule that fails, and none at all.
func TestTheToolsReportAPictureThatFailsAndRunWithoutAnEmitterOrScanner(t *testing.T) {
	registry := builtin.New()
	deps := tools.Deps{Picture: failingPicture{}, Stuck: failingScan{}, Now: noon}
	if err := tools.Register(registry, deps); err != nil {
		t.Fatal(err)
	}
	if err := tools.Register(registry, deps); !errors.Is(err, builtin.ErrDuplicate) {
		t.Errorf("registering twice gave %v", err)
	}
	r := &rig{registry: registry}
	names := []string{"picture.take", "picture.read", "picture.stuck", "picture.unhandled", "picture.measures"}
	for _, name := range names {
		if _, err := r.call(t, "acme", "intake", name, `{}`); err == nil {
			t.Errorf("%s hid a failure", name)
		}
	}
	deps.Stuck = nil
	quiet := builtin.New()
	if err := tools.Register(quiet, deps); err != nil {
		t.Fatal(err)
	}
	if _, err := (&rig{registry: quiet}).call(t, "acme", "watch", "picture.stuck", `{}`); err == nil {
		t.Error("a failing picture's stuck list was hidden")
	}
}

// @obligation AC-99
// TestTakeGivesQueuedHappeningsPageByPage queues three happenings and takes them two at a time with the cursor.
func TestTakeGivesQueuedHappeningsPageByPage(t *testing.T) {
	r := newRig(t)
	batch := []brain.Happening{}
	for n := range 3 {
		batch = append(batch, brain.Happening{Tool: "stripe", SourceID: "evt_" + strconv.Itoa(n), At: noon(), What: "x"})
	}
	if _, err := r.table.Queue(context.Background(), "acme", batch); err != nil {
		t.Fatal(err)
	}
	first, err := r.call(t, "acme", "intake", "picture.take", `{"limit":2}`)
	if err != nil || len(first["happenings"].([]any)) != 2 || first["next"] == "" {
		t.Fatalf("the first page gave %v %v", first, err)
	}
	second, err := r.call(t, "acme", "intake", "picture.take", `{"limit":2,"cursor":"`+first["next"].(string)+`"}`)
	if err != nil || len(second["happenings"].([]any)) != 1 || second["next"] != "" {
		t.Fatalf("the second page gave %v %v", second, err)
	}
}
