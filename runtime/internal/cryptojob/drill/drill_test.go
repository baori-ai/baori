//go:build swapdrill

package drill_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/drill"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// The shipped suite file, as the release build embeds it.
const shipped = "../../../../packages/contract/crypto/crypto-suite.json"

// staleMAC is a drill driver whose mac wiring is broken: it still answers with the original hmac-sha256, as a job
// whose registry wiring never reached the new driver would.
type staleMAC struct{ drill.Driver }

func (staleMAC) Name() string { return "swap-drill-stale-mac" }

func (staleMAC) MAC(key, msg []byte) []byte {
	d, _ := driver.Lookup("hmac-sha256")
	if m, ok := d.(driver.MACDriver); ok {
		return m.MAC(key, msg)
	}
	return nil
}

//nolint:gochecknoinits // registers the broken driver once for AC-56
func init() { driver.Register(staleMAC{}) }

func base(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(shipped)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// views give the conformance harness one driver kind at a time, since the drill driver is every kind.
type (
	signView   struct{ driver.SignDriver }
	sealView   struct{ driver.SealDriver }
	digestView struct{ driver.DigestDriver }
)

// conformance runs the shared harness on the drill driver's kind for job j. The harness's other-algorithm case for mac
// and kdf reads the shipped suite, so those jobs are checked by drill.Step instead: the job used the drill driver and
// made the same value again after switching back. The drill never swaps transit.
func conformance(t *testing.T, j suite.Job) {
	t.Helper()
	d := drill.Driver{}
	found, _ := driver.Lookup("ecdsa-p256-sha256")
	other, _ := found.(driver.SignDriver)
	switch j {
	case suite.JobSignLongLived, suite.JobSignRequest:
		drivertest.Run(t, signView{d}, other)
	case suite.JobSeal:
		drivertest.Run(t, sealView{d}, nil)
	case suite.JobDigest:
		drivertest.Run(t, digestView{d}, nil)
	case suite.JobMAC, suite.JobKeyedDigest, suite.JobKDF, suite.JobTransit:
	default:
	}
}

// @obligation AC-55
func TestAC55EveryJobIsSwappedToTheDrillDriverAndBackAndDataMadeBeforeStillOpens(t *testing.T) {
	b := base(t)
	s, err := suite.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	swaps := drill.Swaps(s)
	jobs := map[suite.Job]bool{}
	for _, w := range swaps {
		jobs[w.Job] = true
	}
	if len(jobs) != len(suite.Jobs())-1 || len(swaps) != len(jobs)+1 {
		t.Fatalf("the drill must swap every job but transit and both long-lived locks, got %v", swaps)
	}
	for _, w := range swaps {
		t.Run(w.String(), func(t *testing.T) {
			conformance(t, w.Job)
			if err := drill.Step(b, w, drill.Name, time.Now(), cryptojob.UseSuite); err != nil {
				t.Fatal(err)
			}
		})
	}
	after, err := os.ReadFile(shipped)
	if err != nil || string(after) != string(b) {
		t.Fatal("the drill changed the shipped suite file")
	}
	if _, err := suite.Load(); err != nil {
		t.Fatalf("the embedded suite must still load after the drill: %v", err)
	}
}

// @obligation AC-9
func TestAC9ASuiteCopyNamingTheDrillDriverMakesTheJobUseItWithNoCodeChange(t *testing.T) {
	copied, err := drill.Switch(base(t), drill.Swap{Job: suite.JobDigest}, drill.Name, time.Now().AddDate(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	s, err := suite.Parse(copied)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := cryptojob.Digest([]byte("x"))
	restore := cryptojob.UseSuite(s)
	during, err := cryptojob.Digest([]byte("x"))
	restore()
	if err != nil || len(before) != 32 || len(during) != 64 {
		t.Fatalf("the digest job did not follow the suite: %d then %d bytes, %v", len(before), len(during), err)
	}
}

// @obligation AC-56
func TestAC56OneJobsBrokenWiringFailsTheDrill(t *testing.T) {
	failed := drill.Run(base(t), "swap-drill-stale-mac", time.Now(), cryptojob.UseSuite)
	var named []string
	for _, err := range failed {
		named = append(named, err.Error())
	}
	joined := strings.Join(named, "\n")
	if !strings.Contains(joined, "mac during the switch: the job did not use the switched driver") {
		t.Fatalf("the drill must fail the mac job whose wiring is broken, got:\n%s", joined)
	}
	for _, err := range failed {
		if !strings.HasPrefix(err.Error(), "mac ") && !strings.HasPrefix(err.Error(), "keyedDigest ") {
			t.Fatalf("only the jobs on the broken mac wiring may fail, got: %v", err)
		}
	}
	if left := drill.Run(base(t), drill.Name, time.Now(), cryptojob.UseSuite); len(left) != 0 {
		t.Fatalf("the drill with its real driver must pass: %v", left)
	}
}

func TestSwitchRefusesASwapTheSuiteDoesNotHave(t *testing.T) {
	b := base(t)
	if _, err := drill.Switch(b, drill.Swap{Job: suite.JobMAC, Lock: 1}, drill.Name, time.Now()); err == nil {
		t.Fatal("a second mac lock must be refused")
	}
	if _, err := drill.Switch([]byte("{"), drill.Swap{Job: suite.JobMAC}, drill.Name, time.Now()); err == nil {
		t.Fatal("a broken suite must be refused")
	}
	if err := drill.Step(b, drill.Swap{Job: suite.JobMAC}, "no-such-driver", time.Now(), cryptojob.UseSuite); err == nil {
		t.Fatal("a swap to an unregistered driver must fail the step")
	}
}

// @obligation AC-9
// TestAC9TheRequestJobSignsWithTheAlgorithmTheSuiteFileNames reads only the embedded crypto-suite.json. The proof
// file test/crypto-swap-drill-go-proof.test.ts runs it once as shipped and once with go -overlay replacing that file
// by a copy naming ml-dsa-65 for signing.request: the file changes, no code does, and the job follows it.
func TestAC9TheRequestJobSignsWithTheAlgorithmTheSuiteFileNames(t *testing.T) {
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	named, other := s.Signing.Request, "ml-dsa-65"
	if named == other {
		other = "ecdsa-p256-sha256"
	}
	k, _, err := cryptojob.NewSigningKey(suite.JobSignRequest, named, "g1", nil)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := cryptojob.SignRequest(k, []byte("request"))
	if err != nil || cryptojob.VerifyRequest(k.Public(), []byte("request"), sig) != nil {
		t.Fatalf("the request job did not sign with %s: %v", named, err)
	}
	if _, _, err := cryptojob.NewSigningKey(suite.JobSignRequest, other, "g1", nil); err == nil {
		t.Fatalf("the request job still takes %s", other)
	}
	t.Logf("the request job signed with %s", named)
}
