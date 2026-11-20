package egret

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
)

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
