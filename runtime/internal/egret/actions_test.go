package egret

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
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
	exec.Apply(DesiredState{Actions: []Action{ActionHealth}})
	exec.Apply(DesiredState{Actions: []Action{ActionHealth, Action("shell")}})
	if len(audit.records) != 2 {
		t.Fatalf("the audit did not record every action: %+v", audit.records)
	}
	if !audit.records[0].At.Equal(clock.now) {
		t.Fatalf("the audit record carried no timestamp: %+v", audit.records[0])
	}
	if audit.records[0].Code != CodeApplied || audit.records[1].Code != CodeActionOffList {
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
	runner := ContainerRunner{Project: projectBaori, Name: nameGuard, Dir: dir, Engine: &fakeEngine{}}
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
	runner := ContainerRunner{Project: projectBaori, Name: nameGuard, Dir: dir, Engine: engine}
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

// cosignImage is a desired state over the imagesig fixtures: a real cosign simple-signing payload and its signature for
// one digest in one registry, with the customer key that made it.
func cosignImage(t *testing.T) (*ecdsa.PublicKey, *ecdsa.PublicKey, DesiredState) {
	t.Helper()
	read := func(name string) []byte {
		data, err := fileAt{filepath.Join("..", "imagesig", "testdata", name)}.read()
		if err != nil {
			t.Fatalf("reading the cosign fixture %s: %v", name, err)
		}
		return data
	}
	key, err := imagesig.ParseKey(read("cosign.pub"))
	if err != nil {
		t.Fatalf("parsing the cosign key: %v", err)
	}
	other, err := imagesig.ParseKey(read("other.pub"))
	if err != nil {
		t.Fatalf("parsing the other key: %v", err)
	}
	desired := DesiredState{
		Registry: cosignRegistry, ImageDigest: strings.TrimSpace(string(read("digest"))),
		ImagePayload:   base64.StdEncoding.EncodeToString(read("payload.json")),
		ImageSignature: strings.TrimSpace(string(read("payload.sig"))),
	}
	return ecdsaOf(t, key), ecdsaOf(t, other), desired
}

// ecdsaOf reads the ECDSA key a parsed cosign public key holds, for the executor's image key.
func ecdsaOf(t *testing.T, key cryptojob.PublicKey) *ecdsa.PublicKey {
	t.Helper()
	parsed, err := x509.ParsePKIXPublicKey(key.Bytes)
	if err != nil {
		t.Fatalf("reading the key's SPKI: %v", err)
	}
	return parsed.(*ecdsa.PublicKey)
}

const (
	cosignRegistry = "registry.example.test/acme/agent"
	projectBaori   = "baori"
	nameAgent      = "agent"
)

// TestRunsOnlyTheClosedList proves the executor runs only the closed action list and reports every step applied for a
// good document whose image the cosign verifier accepts.
func TestRunsOnlyTheClosedList(t *testing.T) {
	key, _, desired := cosignImage(t)
	runner := &recordingRunner{}
	exec := Executor{ImageKey: key, Registries: map[string]bool{cosignRegistry: true}, Runner: runner}
	desired.Actions = Allowed()
	reports := exec.Apply(desired)
	if len(reports) != len(Allowed()) {
		t.Fatalf("not every action reported: %+v", reports)
	}
	for _, report := range reports {
		if report.Code != CodeApplied {
			t.Fatalf("an on-list action was not applied: %+v", report)
		}
	}
}

// @obligation AC-8
// TestAc8RefusesAnActionOffTheListBeforeAnyRuns proves an action off the closed list is refused and reported with
// action-off-list, and no action of the document runs, not even one listed before it, so nothing is partly run.
func TestAc8RefusesAnActionOffTheListBeforeAnyRuns(t *testing.T) {
	runner := &recordingRunner{}
	exec := Executor{Registries: map[string]bool{regAllowed: true}, Runner: runner}
	desired := DesiredState{Actions: []Action{ActionHealth, ActionWriteConfig, Action("shell"), ActionReport}}
	reports := exec.Apply(desired)
	if len(reports) != 1 || reports[0].Action != Action("shell") || reports[0].Code != CodeActionOffList {
		t.Fatalf("an unknown action was not refused and reported alone: %+v", reports)
	}
	if len(runner.ran) != 0 {
		t.Fatalf("an action of a refused document ran: %v", runner.ran)
	}
}

// @obligation AC-14
// TestVerifyImageUsesCosignVerifier proves verify-image goes through imagesig: an unsigned image, a wrong-key image, a
// tag-only image and a tampered payload are each refused with image-refused before any container starts, a good cosign
// signature is accepted, and the raw ECDSA-over-digest check is gone from the executor's source.
func TestVerifyImageUsesCosignVerifier(t *testing.T) {
	key, other, good := cosignImage(t)
	engine := &fakeEngine{}
	runner := ContainerRunner{Project: projectBaori, Name: nameAgent, Dir: t.TempDir(), Engine: engine}
	exec := Executor{ImageKey: key, Registries: map[string]bool{cosignRegistry: true}, Runner: runner}
	good.Actions = []Action{ActionVerifyImage, ActionStart}
	unsigned, tagOnly, tampered, notBase64 := good, good, good, good
	unsigned.ImageSignature, unsigned.ImagePayload = "", ""
	tagOnly.ImageDigest = "latest"
	tampered.ImagePayload = base64.StdEncoding.EncodeToString([]byte(`{"critical":{}}`))
	notBase64.ImagePayload = "%%%"
	refused := map[string]DesiredState{
		"unsigned": unsigned, "tag-only": tagOnly, "tampered": tampered, "not-base64": notBase64,
	}
	for name, desired := range refused {
		expectImageRefused(t, exec, name, desired)
	}
	expectImageRefused(t, Executor{ImageKey: other, Runner: runner}, "wrong-key", good)
	if len(engine.started) != 0 {
		t.Fatalf("a container started for a refused image: %+v", engine.started)
	}
	if reports := exec.Apply(good); reports[1].Code != CodeApplied || len(engine.started) != 1 {
		t.Fatalf("a good cosign image was not verified and started: %+v", reports)
	}
	source, err := fileAt{"actions.go"}.read()
	text := string(source)
	if err != nil || strings.Contains(text, "VerifyASN1") || !strings.Contains(text, "imagesig.CheckImage") {
		t.Fatalf("the raw ECDSA-over-digest check is still in the executor: %v", err)
	}
}

func expectImageRefused(t *testing.T, exec Executor, name string, desired DesiredState) {
	t.Helper()
	if reports := exec.Apply(desired); len(reports) != 1 || reports[0].Code != CodeImageRefused {
		t.Fatalf("a %s image was not refused before start: %+v", name, reports)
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
	reports := exec.Apply(DesiredState{Actions: []Action{ActionHealth, ActionStop, ActionReport}})
	if reports[len(reports)-1].Action != ActionStop {
		t.Fatalf("a runner error did not stop the apply: %+v", reports)
	}
}

// @obligation AC-14
// @obligation INV-4
// TestAc14StartChecksTheImageWithoutVerifyImage proves start and replace check the image themselves: for the action
// lists [start], [replace] and [start, verify-image] an unsigned or wrong-key image is refused with image-refused and
// the engine is never asked to start a container.
func TestAc14StartChecksTheImageWithoutVerifyImage(t *testing.T) {
	key, other, good := cosignImage(t)
	unsigned := good
	unsigned.ImageSignature, unsigned.ImagePayload = "", ""
	lists := [][]Action{{ActionStart}, {ActionReplace}, {ActionStart, ActionVerifyImage}}
	images := map[string]struct {
		key     *ecdsa.PublicKey
		desired DesiredState
	}{"unsigned": {key, unsigned}, "wrong-key": {other, good}}
	for _, actions := range lists {
		for name, image := range images {
			engine := &fakeEngine{}
			runner := ContainerRunner{Project: projectBaori, Name: nameAgent, Dir: t.TempDir(), Engine: engine}
			exec := Executor{ImageKey: image.key, Registries: map[string]bool{cosignRegistry: true}, Runner: runner}
			desired := image.desired
			desired.Actions = actions
			reports := exec.Apply(desired)
			if len(reports) != 1 || reports[0].Code != CodeImageRefused || len(engine.started) != 0 {
				t.Fatalf("%v with a %s image reached the engine: %+v %+v", actions, name, reports, engine.started)
			}
		}
	}
	engine := &fakeEngine{}
	runner := ContainerRunner{Project: projectBaori, Name: nameAgent, Dir: t.TempDir(), Engine: engine}
	good.Actions = []Action{ActionStart}
	exec := Executor{ImageKey: key, Registries: map[string]bool{cosignRegistry: true}, Runner: runner}
	if reports := exec.Apply(good); reports[0].Code != CodeApplied || len(engine.started) != 1 {
		t.Fatalf("a signed image did not start on [start]: %+v", reports)
	}
}

type admittedImages map[string]string

func (a admittedImages) ImageOf(desired DesiredState) (string, bool) {
	image, ok := a[desired.ReleaseDigest]
	return image, ok
}

// @obligation AC-33
// TestReleaseImagesReplaceTheImageKey proves that with the release gate bound the executor needs no image key: start
// runs the image the admitted release may run, for a source target the image the server builder made, and a release
// the gate did not admit starts nothing and is refused with image-refused.
func TestReleaseImagesReplaceTheImageKey(t *testing.T) {
	cases := map[string]struct{ release, code, started string }{
		"an admitted release runs its image":  {"sha256:a", CodeApplied, "sha256:built"},
		"a release not admitted runs nothing": {"sha256:b", CodeImageRefused, ""},
	}
	for name, c := range cases {
		engine := &fakeEngine{}
		runner := ContainerRunner{Project: projectBaori, Name: nameAgent, Dir: t.TempDir(), Engine: engine}
		exec := Executor{Runner: runner, Releases: admittedImages{"sha256:a": "sha256:built"}}
		reports := exec.Apply(DesiredState{ReleaseDigest: c.release, Actions: []Action{ActionStart}})
		var started string
		if len(engine.started) == 1 {
			started = engine.started[0].Image
		}
		if reports[0].Code != c.code || started != c.started {
			t.Fatalf("%s: got %s starting %q, want %s starting %q", name, reports[0].Code, started, c.code, c.started)
		}
	}
}
