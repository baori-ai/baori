package policyapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// writeSigned writes a policy and its bundle into a folder and names the two files.
func writeSigned(t *testing.T, payload, bundle []byte) Files {
	t.Helper()
	dir := t.TempDir()
	files := Files{
		Policy: filepath.Join(dir, "trust-policy.json"), Bundle: filepath.Join(dir, "trust-policy.sigstore.json"),
	}
	if err := os.WriteFile(files.Policy, payload, 0o600); err != nil {
		t.Fatalf("writing the policy: %v", err)
	}
	if err := os.WriteFile(files.Bundle, bundle, 0o600); err != nil {
		t.Fatalf("writing the bundle: %v", err)
	}
	return files
}

// firstOf is a test double of the chain verifier's first policy check holding the rules the install relies on:
// sequence 1, previous null, signed by its own keys, as many as it requires. The real check is the chain verifier's,
// wired in the integration step.
func firstOf(bundle []byte) (chain.Signed, error) {
	payload, err := payloadOf(bundle)
	if err != nil {
		return chain.Signed{}, err
	}
	checker, err := newChecker()
	if err != nil {
		return chain.Signed{}, err
	}
	policy, err := readPolicy(checker, payload)
	if err != nil {
		return chain.Signed{}, err
	}
	if policy.Sequence != 1 {
		return chain.Signed{}, chain.Refuse(codeSequenceSkipped)
	}
	if policy.Previous != nil {
		return chain.Signed{}, chain.Refuse("policy-previous-mismatch")
	}
	signers, err := signersUnder(policy, bundle)
	if err != nil {
		return chain.Signed{}, chain.Refuse("policy-signer-outside")
	}
	if int64(len(signers)) < policy.SignersRequired {
		return chain.Signed{}, chain.Refuse("policy-signatures-short")
	}
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundle, Signers: signers}, nil
}

func installOn(store chain.PolicyStore) Install {
	return Install{Store: store, First: firstOf}
}

// TestFirstPolicyCheckedByMachine proves the install command's first policy is stored as sequence 1 with previous
// null when its own keys signed it, and a rerun changes nothing.
//
// @obligation AC-8
func TestFirstPolicyCheckedByMachine(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	files := writeSigned(t, policy.Payload, policy.Bundle)
	store := &memoryStore{}
	env := map[string]string{EnvPolicyFile: files.Policy, EnvBundleFile: files.Bundle}
	install := installOn(store).FromEnv(func(name string) string { return env[name] })
	for range 2 {
		if err := install(context.Background()); err != nil {
			t.Fatalf("the first policy was refused: %v", err)
		}
	}
	history, _ := store.History()
	if len(history) != 1 || history[0].Digest != policy.Digest || history[0].Signers[0] != first.id {
		t.Fatalf("the first policy was not stored once with its signer: %d", len(history))
	}
	stored, _ := policyOf(history[0].Payload)
	if stored.Sequence != 1 || stored.Previous != nil {
		t.Fatalf("the stored first policy is sequence %d", stored.Sequence)
	}
}

// firstCase is one first policy the install refuses, and the code.
type firstCase struct {
	name   string
	policy func(contract.TrustPolicy) contract.TrustPolicy
	signer bool
	code   string
}

// TestFirstPolicyRefusals proves a first policy the chain verifier refuses is refused by its C10 code, and nothing is
// stored.
func TestFirstPolicyRefusals(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	cases := []firstCase{
		{
			"sequence 2", func(p contract.TrustPolicy) contract.TrustPolicy { p.Sequence = 2; return p }, true,
			"policy-sequence-skipped",
		},
		{"a previous digest", func(p contract.TrustPolicy) contract.TrustPolicy {
			d := contract.Digest(chain.DigestOf([]byte("0")))
			p.Previous = &d
			return p
		}, true, "policy-previous-mismatch"},
		{
			"an outside signer", func(p contract.TrustPolicy) contract.TrustPolicy { return p }, false,
			"policy-signer-outside",
		},
		{
			"one of two signers", func(p contract.TrustPolicy) contract.TrustPolicy { p.SignersRequired = 2; return p },
			true, "policy-signatures-short",
		},
	}
	for _, c := range cases {
		signer := first
		if !c.signer {
			signer = newTestKey(t)
		}
		policy := signedPolicy(t, c.policy(policyOfKeys(1, "", first, second)), signer)
		store := &memoryStore{}
		err := installOn(store).Run(context.Background(), writeSigned(t, policy.Payload, policy.Bundle))
		if codeIn(err) != c.code {
			t.Fatalf("%s answered %v, want %s", c.name, err, c.code)
		}
		if history, _ := store.History(); len(history) != 0 {
			t.Fatalf("%s was stored", c.name)
		}
	}
}

// TestFirstPolicyFileRefusals proves a missing name, a missing file, a policy file that is not the bundle's payload,
// a file over 256 KiB, another first policy on a server that holds one and a broken store each stop enrolment.
func TestFirstPolicyFileRefusals(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	other := signedPolicy(t, policyOfKeys(1, "", second, first), first)
	if err := installOn(&memoryStore{}).FromEnv(func(string) string { return "" })(context.Background()); err == nil {
		t.Fatalf("an install command with no first policy passed")
	}
	missing := Files{Policy: missingFile, Bundle: missingFile}
	if err := installOn(&memoryStore{}).Run(context.Background(), missing); err == nil {
		t.Fatalf("a missing file passed")
	}
	mismatch := writeSigned(t, other.Payload, policy.Bundle)
	if code := codeIn(installOn(&memoryStore{}).Run(context.Background(), mismatch)); code != CodeDigestMismatch {
		t.Fatalf("a policy file that is not the bundle's payload answered %q", code)
	}
	big := writeSigned(t, make([]byte, chain.PolicyMaxBody+1), policy.Bundle)
	if code := codeIn(installOn(&memoryStore{}).Run(context.Background(), big)); code != chain.CodeBodyTooLarge {
		t.Fatalf("a policy over 256 KiB answered %q", code)
	}
	held := &memoryStore{history: []chain.Signed{other}}
	files := writeSigned(t, policy.Payload, policy.Bundle)
	if code := codeIn(installOn(held).Run(context.Background(), files)); code != codeSequenceSkipped {
		t.Fatalf("a second first policy answered %q", code)
	}
	for _, broken := range []*memoryStore{{failRead: errors.New("disk gone")}, {failAdd: errors.New("disk full")}} {
		if err := installOn(broken).Run(context.Background(), files); err == nil {
			t.Fatalf("a broken store passed")
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := installOn(&memoryStore{}).Run(cancelled, files); err == nil {
		t.Fatalf("a cancelled install passed")
	}
}

// TestFirstPolicyDigestFromTheInstallCommand proves the first policy is checked against the digest the install command
// carries: another digest is digest-mismatch with nothing stored, and the policy's own digest installs it.
func TestFirstPolicyDigestFromTheInstallCommand(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	files := writeSigned(t, policy.Payload, policy.Bundle)
	store := &memoryStore{}
	env := map[string]string{
		EnvPolicyFile: files.Policy, EnvBundleFile: files.Bundle, EnvPolicyDigest: chain.DigestOf([]byte("stale")),
	}
	install := installOn(store).FromEnv(func(name string) string { return env[name] })
	if err := install(context.Background()); codeOf(err) != CodeDigestMismatch {
		t.Fatalf("got %v, want digest-mismatch", err)
	}
	if history, _ := store.History(); len(history) != 0 {
		t.Fatal("got a policy stored under another digest")
	}
	env[EnvPolicyDigest] = policy.Digest
	if err := install(context.Background()); err != nil {
		t.Fatalf("got %v, want the policy installed", err)
	}
}
