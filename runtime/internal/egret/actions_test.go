package egret

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type recordingAudit struct {
	records []AuditRecord
}

func (a *recordingAudit) Record(record AuditRecord) {
	a.records = append(a.records, record)
}

type fakeEngine struct {
	started []ContainerSpec
	stopped []ContainerSpec
}

func (e *fakeEngine) Start(spec ContainerSpec) error {
	e.started = append(e.started, spec)
	return nil
}

func (e *fakeEngine) Stop(spec ContainerSpec) error {
	e.stopped = append(e.stopped, spec)
	return nil
}

// @obligation AC-21
// AC-21: the executor keeps a local timestamped audit record of every state-changing action it runs or refuses, beyond
// the outcome codes it sends to Egret.
func TestAc21AuditsEveryStateChangingAction(t *testing.T) {
	audit := &recordingAudit{}
	clock := fixedClock{now: time.Unix(1234, 0)}
	exec := Executor{
		Registries: map[string]bool{regAllowed: true}, Runner: &recordingRunner{}, Clock: clock, Audit: audit,
	}
	exec.Apply(DesiredState{Actions: []Action{ActionHealth, Action("shell")}})
	if len(audit.records) != 2 {
		t.Fatalf("the audit did not record every action: %+v", audit.records)
	}
	if !audit.records[0].At.Equal(clock.now) {
		t.Fatalf("the audit record carried no timestamp: %+v", audit.records[0])
	}
	if audit.records[0].Code != CodeApplied || audit.records[1].Code != CodeActionRefused {
		t.Fatalf("the audit did not record the outcome codes: %+v", audit.records)
	}
}

func TestAuditWithoutAClockRecordsAZeroTime(t *testing.T) {
	audit := &recordingAudit{}
	exec := Executor{Registries: map[string]bool{regAllowed: true}, Runner: &recordingRunner{}, Audit: audit}
	exec.Apply(DesiredState{Actions: []Action{ActionHealth}})
	if len(audit.records) != 1 || !audit.records[0].At.IsZero() {
		t.Fatalf("an audit with no clock did not record a zero time: %+v", audit.records)
	}
}

func TestContainerRunnerNoOpActionsAndPolicy(t *testing.T) {
	dir := t.TempDir()
	runner := ContainerRunner{Project: "baori", Name: nameGuard, Dir: dir, Engine: &fakeEngine{}}
	for _, action := range []Action{ActionPull, ActionVerifyImage, ActionHealth, ActionReport, ActionDrain} {
		if err := runner.Run(action, DesiredState{}); err != nil {
			t.Fatalf("an on-list action %q was refused: %v", action, err)
		}
	}
	if err := runner.Run(ActionWritePolicy, DesiredState{PolicyVersion: "p7"}); err != nil {
		t.Fatalf("write-policy was refused: %v", err)
	}
	if err := runner.Run(ActionWriteConfig, DesiredState{ConfigVersion: "a config name"}); !errors.Is(err, ErrRefused) {
		t.Fatalf("a free-form config version was not refused: %v", err)
	}
}

// @obligation AC-27
// AC-27: the Runner seam inside the egret package starts, stops and replaces the Baori containers from a fixed
// template, with no shell and no free path: an image digest carrying a path or a shell character is refused.
func TestAc27ContainerRunnerUsesTemplateNoFreePath(t *testing.T) {
	engine := &fakeEngine{}
	dir := t.TempDir()
	runner := ContainerRunner{Project: "baori", Name: nameGuard, Dir: dir, Engine: engine}
	runnerStartsFromTemplate(t, runner, engine, dir)
	runnerRefusesFreePaths(t, runner)
	runnerStopsAndWrites(t, runner, engine, dir)
}

func runnerStartsFromTemplate(t *testing.T, runner ContainerRunner, engine *fakeEngine, dir string) {
	t.Helper()
	if err := runner.Run(ActionStart, DesiredState{ImageDigest: "sha256:abc"}); err != nil {
		t.Fatalf("a good start was refused: %v", err)
	}
	if len(engine.started) != 1 || engine.started[0].Name != nameGuard || engine.started[0].Dir != dir {
		t.Fatalf("the runner did not use the fixed template: %+v", engine.started)
	}
}

func runnerRefusesFreePaths(t *testing.T, runner ContainerRunner) {
	t.Helper()
	for _, digest := range []string{"/bin/sh", "../escape", "a; rm -rf", "repo/image"} {
		if err := runner.Run(ActionReplace, DesiredState{ImageDigest: digest}); !errors.Is(err, ErrRefused) {
			t.Fatalf("a free path or shell digest %q was not refused: %v", digest, err)
		}
	}
	if err := runner.Run(Action("shell"), DesiredState{}); !errors.Is(err, ErrRefused) {
		t.Fatalf("an action off the list was not refused by the runner: %v", err)
	}
}

func runnerStopsAndWrites(t *testing.T, runner ContainerRunner, engine *fakeEngine, dir string) {
	t.Helper()
	if err := runner.Run(ActionStop, DesiredState{}); err != nil || len(engine.stopped) != 1 {
		t.Fatalf("stop did not route to the engine: %v %+v", err, engine.stopped)
	}
	if err := runner.Run(ActionWriteConfig, DesiredState{ConfigVersion: "v2"}); err != nil {
		t.Fatalf("write-config was refused: %v", err)
	}
	data, err := fileAt{filepath.Join(dir, "config")}.read()
	if err != nil || string(data) != "v2" {
		t.Fatalf("write-config did not write within the connector directory: %q %v", data, err)
	}
}

type recordingRunner struct {
	ran  []Action
	fail Action
}

func (r *recordingRunner) Run(action Action, _ DesiredState) error {
	r.ran = append(r.ran, action)
	if action == r.fail {
		return errors.New("the runner failed")
	}
	return nil
}

func signImage(key *ecdsa.PrivateKey, digest string) string {
	sum := sha256.Sum256([]byte(digest))
	raw, _ := ecdsa.SignASN1(rand.Reader, key, sum[:])
	return base64.StdEncoding.EncodeToString(raw)
}

// @obligation AC-5
// AC-5: the executor runs only the closed action list and reports every step applied for a good document.
func TestAc5RunsOnlyTheClosedList(t *testing.T) {
	key := newKey(t)
	runner := &recordingRunner{}
	exec := Executor{ImageKey: &key.PublicKey, Registries: map[string]bool{regAllowed: true}, Runner: runner}
	desired := DesiredState{
		Registry: regAllowed, ImageDigest: digestABC, ImageSignature: signImage(key, digestABC),
		Actions: Allowed(),
	}
	reports := exec.Apply(desired)
	if len(reports) != len(Allowed()) {
		t.Fatalf("not every action reported: %d", len(reports))
	}
	for _, report := range reports {
		if report.Code != CodeApplied {
			t.Fatalf("an on-list action was not applied: %+v", report)
		}
	}
}

// @obligation AC-5
// AC-5: an action off the closed list is refused and reported, and nothing after it runs (INV-1, EC-7).
func TestAc5RefusesAnActionOffTheList(t *testing.T) {
	runner := &recordingRunner{}
	exec := Executor{Registries: map[string]bool{regAllowed: true}, Runner: runner}
	desired := DesiredState{Actions: []Action{ActionHealth, Action("shell"), ActionReport}}
	reports := exec.Apply(desired)
	last := reports[len(reports)-1]
	if last.Action != Action("shell") || last.Code != CodeActionRefused {
		t.Fatalf("an unknown action was not refused and reported: %+v", last)
	}
	for _, ran := range runner.ran {
		if ran == ActionReport {
			t.Fatalf("an action after the refused one ran")
		}
	}
}

// @obligation AC-5
// AC-5: an unsigned or wrongly signed image is refused (EC-8).
func TestAc5RefusesAnUnsignedOrWrongKeyImage(t *testing.T) {
	key, attacker := newKey(t), newKey(t)
	exec := Executor{ImageKey: &key.PublicKey, Registries: map[string]bool{regAllowed: true}, Runner: &recordingRunner{}}
	unsigned := DesiredState{Registry: regAllowed, ImageDigest: digestABC, Actions: []Action{ActionVerifyImage}}
	if exec.Apply(unsigned)[0].Code != CodeImageRefused {
		t.Fatalf("an unsigned image was not refused")
	}
	wrong := DesiredState{
		Registry: regAllowed, ImageDigest: digestABC,
		ImageSignature: signImage(attacker, digestABC), Actions: []Action{ActionVerifyImage},
	}
	if exec.Apply(wrong)[0].Code != CodeImageRefused {
		t.Fatalf("an image signed with the wrong key was not refused")
	}
}

// @obligation AC-5
// AC-5: a pull from a registry not on the allow-list is refused.
func TestAc5RefusesAnUnlistedRegistry(t *testing.T) {
	exec := Executor{Registries: map[string]bool{regAllowed: true}, Runner: &recordingRunner{}}
	desired := DesiredState{Registry: "elsewhere", Actions: []Action{ActionPull}}
	if exec.Apply(desired)[0].Code != CodeRegistryBad {
		t.Fatalf("an unlisted registry was not refused")
	}
}

// @obligation INV-1
// INV-1: the closed list never holds a shell, a free path, a free image, an extra mount or a privileged flag.
func TestInv1ClosedListHoldsNothingDangerous(t *testing.T) {
	for _, forbidden := range []Action{"shell", "exec", "mount", "privileged", "run-path", "any-image"} {
		if forbidden.OnList() {
			t.Fatalf("the closed list holds a forbidden action: %q", forbidden)
		}
	}
	if len(Allowed()) != 10 {
		t.Fatalf("the closed list changed size: %d", len(Allowed()))
	}
}

func TestExecutorStopsOnARunnerError(t *testing.T) {
	runner := &recordingRunner{fail: ActionStop}
	exec := Executor{Runner: runner}
	reports := exec.Apply(DesiredState{Actions: []Action{ActionStart, ActionStop, ActionReport}})
	if reports[len(reports)-1].Action != ActionStop {
		t.Fatalf("a runner error did not stop the apply: %+v", reports)
	}
}
