package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/apply"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
)

// installed is a wired connector holding its first policy, with the chain parts opened over the same folder.
func installed(t *testing.T, first, second signingKey) (wiredChain, chainParts) {
	t.Helper()
	c := wireChain(t, signed(t, policyWith(1, "", first, second), first))
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	parts, err := (wiring{ctx: t.Context(), clock: chainClock{}, log: &bytes.Buffer{}}).chainOf(envFrom(c.env), c.dir)
	if err != nil {
		t.Fatalf("opening the chain parts: %v", err)
	}
	return c, parts
}

// @obligation AC-3
// @obligation AC-39
// TestBreakGlassRunsOnTheServer proves "connector break-glass" appends a next policy signed by one new presence key,
// prints the warning for the devices of the previous policy, and holds production with production-break-glass-hold;
// wrong arguments print how to run it.
func TestBreakGlassRunsOnTheServer(t *testing.T) {
	one, two, fresh := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	c, parts := installed(t, one, two)
	current, _, _ := parts.current()
	file, bundle := writeFiles(t, signed(t, policyWith(2, current.Signed.Digest, one, two, fresh), fresh))
	var out bytes.Buffer
	run := local{args: []string{file, bundle}, env: envFrom(c.env), out: &out, clock: chainClock{}}
	if err := breakGlass(t.Context(), run); err != nil {
		t.Fatalf("break glass was refused: %v", err)
	}
	if !strings.Contains(out.String(), "2 devices of the previous policy are no longer trusted") {
		t.Fatalf("break glass printed no device warning: %s", out.String())
	}
	if after, _, _ := parts.current(); after.Policy.Sequence != 2 {
		t.Fatalf("break glass did not append the policy: sequence %d", after.Policy.Sequence)
	}
	if codeOf(parts.keeper.Hold()) != "production-break-glass-hold" {
		t.Fatal("production was not held after break glass")
	}
	if runMain([]string{commandBreakGlass}, envFrom(c.env), &out, nil) != 1 ||
		!strings.Contains(out.String(), "connector break-glass <policy file> <bundle file>") {
		t.Fatalf("break glass with no files did not say how to run it: %s", out.String())
	}
}

// TestBreakGlassRecordsOnlyWhatItStored proves break glass records the hold, the old-device warning and the audit
// record only after the policy is stored: an append that fails leaves production unheld, and a stored one names the
// new presence key in the audit even when an old device co-signed, and raises the warning for observed state.
func TestBreakGlassRecordsOnlyWhatItStored(t *testing.T) {
	one, two, fresh := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	c, parts := installed(t, one, two)
	current, _, _ := parts.current()
	file, bundle := writeFiles(t, signed(t, policyWith(2, current.Signed.Digest, one, two, fresh), one, fresh))
	unblock := blockAppends(t, c.dir)
	run := local{args: []string{file, bundle}, env: envFrom(c.env), out: &bytes.Buffer{}, clock: chainClock{}}
	if err := breakGlass(t.Context(), run); err == nil {
		t.Fatal("got break glass through although its policy was not stored")
	}
	if err := parts.keeper.Hold(); err != nil {
		t.Fatalf("got %v, want production unheld when the policy was not stored", err)
	}
	unblock()
	if err := breakGlass(t.Context(), run); err != nil {
		t.Fatalf("break glass was refused: %v", err)
	}
	if audit := auditOf(t, c.dir); !strings.Contains(audit, `"key_id":"`+fresh.id+`"`) || strings.Contains(audit, one.id) {
		t.Fatalf("got the audit %s, want break glass recorded under the new key alone", audit)
	}
	alarm, err := parts.policies.Alarm(chainClock{}.Now())
	if err != nil || alarm.Glass == nil || alarm.Glass.Warned != 2 {
		t.Fatalf("got %+v %v, want the warning for two old devices in observed state", alarm, err)
	}
}

// blockAppends puts a folder where the policy store's lock file goes, so every append fails, and gives the function
// that lets appends through again.
func blockAppends(t *testing.T, dir string) func() {
	t.Helper()
	lock := filepath.Join(dir, "policies", ".append.lock")
	if err := os.RemoveAll(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
	}
}

func auditOf(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "policies", "audit.jsonl")))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestBuilderProxyNeedsItsRegistry proves the build's egress proxy refuses to start with no registry named.
func TestBuilderProxyNeedsItsRegistry(t *testing.T) {
	var out bytes.Buffer
	if runMain([]string{commandProxy}, envFrom(nil), &out, nil) != 1 ||
		!strings.Contains(out.String(), "BAORI_BUILDER_REGISTRY") {
		t.Fatalf("the proxy started with no registry: %s", out.String())
	}
}

// @obligation AC-39
// TestWiredGateIsMadeForThePolicyProject proves the wired release gate is made for the project of the policy in
// force and refuses a desired state for another environment, and test environments keep only their latest build.
func TestWiredGateIsMadeForThePolicyProject(t *testing.T) {
	_, parts := installed(t, newSigningKey(t), newSigningKey(t))
	wired := wiring{ctx: t.Context(), clock: chainClock{}}
	releases := wired.releaseGate(parts, &roadParts{}, &apply.Pipeline{}, stagingEnv)
	desired := egret.DesiredState{Environment: "production"}
	if codeOf(releases.Admit(t.Context(), desired, nil, nil)) != gate.CodeWrongEnvironment {
		t.Fatal("a desired state for another environment was admitted")
	}
	if _, err := releases.gateOf(); err != nil || len(releases.gates) != 1 {
		t.Fatalf("the gate was not kept for the policy project: %v", err)
	}
	for env, strict := range map[string]bool{stagingEnv: false, gate.Production: true, "bank-sandbox": true} {
		if (testCopies{parts: parts, env: env}).strict() != strict {
			t.Fatalf("environment %s strict is not %t", env, strict)
		}
	}
}

// @obligation UE-24
// TestPasskeyCodeCommandPrintsASingleUseCodeForAPolicyPerson proves the server command baori-connector passkey:code
// prints a ten-minute enrol code for a person id and keeps only its hash, and refuses a run with no person or with
// something that is not a person id.
func TestPasskeyCodeCommandPrintsASingleUseCodeForAPolicyPerson(t *testing.T) {
	dir := t.TempDir()
	env := envFrom(map[string]string{dirSetting: dir})
	var out bytes.Buffer
	if runMain([]string{commandPasskey, personFlag, personOne}, env, &out, nil) != 0 {
		t.Fatalf("passkey:code failed: %s", out.String())
	}
	printed := out.String()
	if !strings.Contains(printed, "Enrol code for "+personOne+": ") || !strings.Contains(printed, "10 minutes") {
		t.Fatalf("passkey:code printed %q", printed)
	}
	code := strings.TrimSpace(strings.SplitN(strings.SplitN(printed, ": ", 2)[1], "\n", 2)[0])
	codes, err := os.ReadDir(filepath.Join(dir, "passkeys", "codes"))
	if err != nil || len(codes) != 1 || strings.Contains(codes[0].Name(), code) {
		t.Fatalf("the code was not kept by its hash alone: %v %v", codes, err)
	}
	for _, args := range [][]string{{commandPasskey}, {commandPasskey, personFlag, "not-a-person"}} {
		out.Reset()
		if runMain(args, env, &out, nil) != 1 || !strings.Contains(out.String(), "person id") {
			t.Fatalf("passkey:code %v answered %q", args[1:], out.String())
		}
	}
}
