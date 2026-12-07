package unblockwire_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/unblockwire"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	environment = "production"
	ownAgent    = "refunds"
)

// guard is one guard wired over its settings, with what it logged.
type guard struct {
	o      engine.Options
	logged *bytes.Buffer
}

func wired(t *testing.T, values map[string]string, dev bool) guard {
	t.Helper()
	logged := &bytes.Buffer{}
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	o := unblockwire.Apply(engine.Options{}, unblockwire.Inputs{
		Env: func(name string) string { return values[name] }, Environment: environment, Dev: dev,
		Logger: slog.New(slog.NewTextHandler(logged, nil)),
		Clock:  licence.NewClock(func() time.Time { return at }, t.TempDir()),
	})
	if o.AdmitPlan == nil {
		t.Fatal("no admission was set")
	}
	return guard{o: o, logged: logged}
}

// applied writes a config version for the guard's own agent with the given values into a new applied folder.
func applied(t *testing.T, values string) string {
	t.Helper()
	dir := t.TempDir()
	store := &settings.Store{Dir: dir}
	payload := []byte(`{"values":[` + values + `]}`)
	err := store.Put(settings.Applied{
		Agent: ownAgent, Environment: environment, Sequence: 1, Digest: settings.DigestOf(payload), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// refused fails the test unless err is a refusal the engine answers 422 that also reads as want.
func refused(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, engine.ErrRefused) || !errors.Is(err, want) {
		t.Fatalf("got %v, want a refusal that reads as %v", err, want)
	}
}

// @obligation AC-91
// TestAC91AGuardWithNoAppliedFolderWarnsOnceUnlessItIsADevGuard proves a guard with no applied folder lays nothing
// over and counts nothing, a dev guard says nothing, and a guard with no state folder says its count is in memory.
func TestAC91AGuardWithNoAppliedFolderWarnsOnceUnlessItIsADevGuard(t *testing.T) {
	plain := wired(t, nil, false)
	if plain.o.Settle != nil || plain.o.Unadmit != nil || !strings.Contains(plain.logged.String(), "BAORI_APPLIED_DIR") {
		t.Fatalf("a guard with no applied folder logged %q", plain.logged)
	}
	if spent, err := plain.o.AdmitPlan(&plan.Plan{Agent: ownAgent}); spent != nil || err != nil {
		t.Fatalf("a guard that counts nothing spent %v (%v)", spent, err)
	}
	if dev := wired(t, nil, true); dev.logged.Len() != 0 {
		t.Fatalf("a dev guard logged %q", dev.logged)
	}
	memory := wired(t, map[string]string{settings.AppliedDirSetting: applied(t, "")}, false)
	if !strings.Contains(memory.logged.String(), settings.GuardStateSetting) || memory.o.Unadmit == nil {
		t.Fatalf("a guard with no state folder logged %q", memory.logged)
	}
}

// @obligation AC-13
// TestAC13ARunPastTheDaysMostIsRefusedAndAGivenBackRunStartsAgain proves the day's count refuses a run past
// runs.max_per_day as a refusal, never a fault, and the count given back lets one more run start.
func TestAC13ARunPastTheDaysMostIsRefusedAndAGivenBackRunStartsAgain(t *testing.T) {
	g := wired(t, map[string]string{
		settings.AppliedDirSetting: applied(t, `{"key":"runs.max_per_day","type":"integer","value":1}`),
		settings.GuardStateSetting: t.TempDir(),
	}, false)
	run := &plan.Plan{Agent: ownAgent}
	spent, err := g.o.AdmitPlan(run)
	if _, ok := spent.(settings.DailyToken); !ok || err != nil {
		t.Fatalf("the first run gave %v (%v), want its count's token", spent, err)
	}
	_, err = g.o.AdmitPlan(run)
	refused(t, err, settings.ErrRunsPerDay)
	g.o.Unadmit("not a token")
	g.o.Unadmit(spent)
	if again, err := g.o.AdmitPlan(run); again == nil || err != nil {
		t.Fatalf("the run after one was given back gave %v (%v)", again, err)
	}
	if strings.Contains(g.logged.String(), "level=WARN") {
		t.Errorf("a guard with both folders logged %q", g.logged)
	}
}

// @obligation AC-13
// TestAC13ACountThatCannotBeGivenBackIsLoggedAndKept proves a count the guard cannot give back, because its state
// file no longer reads, is logged with the agent and kept, so the day runs fewer runs, never more.
func TestAC13ACountThatCannotBeGivenBackIsLoggedAndKept(t *testing.T) {
	state := t.TempDir()
	g := wired(t, map[string]string{
		settings.AppliedDirSetting: applied(t, `{"key":"runs.max_per_day","type":"integer","value":2}`),
		settings.GuardStateSetting: state,
	}, false)
	spent, err := g.o.AdmitPlan(&plan.Plan{Agent: ownAgent})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, settings.DailyFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.o.Unadmit(spent)
	if logged := g.logged.String(); !strings.Contains(logged, "still counts") || !strings.Contains(logged, ownAgent) {
		t.Fatalf("a count that could not be given back logged %q", logged)
	}
}

// @obligation AC-91
// TestAC91APausedAgentIsRefusedAndAnUnreadableVersionIsAFault proves a paused agent's run is a refusal, an agent with
// nothing applied keeps its plan, and an applied file that does not read is a fault, never a refusal.
func TestAC91APausedAgentIsRefusedAndAnUnreadableVersionIsAFault(t *testing.T) {
	paused := wired(t, map[string]string{
		settings.AppliedDirSetting: applied(t, `{"key":"pause","type":"boolean","value":true}`),
	}, false)
	_, err := paused.o.Settle(&plan.Plan{Agent: ownAgent})
	refused(t, err, settings.ErrPaused)
	if kept, err := paused.o.Settle(&plan.Plan{Agent: "billing"}); kept != nil || err != nil {
		t.Fatalf("an agent with nothing applied gave %v (%v), want its own plan kept", kept, err)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, settings.AppliedFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	faulty := wired(t, map[string]string{settings.AppliedDirSetting: broken}, true)
	if _, err := faulty.o.Settle(&plan.Plan{Agent: ownAgent}); err == nil || errors.Is(err, engine.ErrRefused) {
		t.Fatalf("an unreadable applied file settled with %v, want a fault", err)
	}
	if _, err := faulty.o.AdmitPlan(&plan.Plan{Agent: ownAgent}); err == nil || errors.Is(err, engine.ErrRefused) {
		t.Fatalf("an unreadable applied file admitted with %v, want a fault", err)
	}
}

// @obligation AC-74
// TestAC74AStoreAgentWithNoLicenceIsRefusedAndTheFlagFolderIsRead proves a store agent with no licence in the
// --licences folder is refused before any count is spent, and with no flag the setting is read as it is.
func TestAC74AStoreAgentWithNoLicenceIsRefusedAndTheFlagFolderIsRead(t *testing.T) {
	values := map[string]string{licence.LicenceDir: "/from/settings"}
	env := unblockwire.WithLicences(func(name string) string { return values[name] }, t.TempDir())
	if got := licence.FolderFrom(env).Dir; got == "/from/settings" {
		t.Fatal("the --licences folder was not read over the setting")
	}
	if env("other") != "" || unblockwire.WithLicences(env, "")(licence.LicenceDir) != env(licence.LicenceDir) {
		t.Fatal("with no flag the settings were changed")
	}
	g := wired(t, map[string]string{licence.LicenceDir: env(licence.LicenceDir)}, false)
	spent, err := g.o.AdmitPlan(&plan.Plan{Agent: licence.Momo})
	if spent != nil {
		t.Fatalf("a refused run spent %v", spent)
	}
	refused(t, err, licence.ErrRefused)
}
