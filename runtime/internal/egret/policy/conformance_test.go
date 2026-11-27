package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/ciidentity"
)

const (
	kindPolicy     = "policy"
	kindBreakGlass = "break-glass"
)

const kitPath = "../../../../packages/contract/conformance/c10-chain/cases.json"

type kitCase struct {
	Name    string          `json:"name"`
	Rule    int             `json:"rule"`
	Kind    string          `json:"kind"`
	Now     time.Time       `json:"now"`
	Current json.RawMessage `json:"current"`
	Bundle  string          `json:"bundle"`
	Verdict string          `json:"verdict"`
	Code    string          `json:"code"`
	Context struct {
		BlockedUntil time.Time `json:"production_blocked_until"`
	} `json:"context"`
}

func readKit(t *testing.T) []kitCase {
	t.Helper()
	raw, err := os.ReadFile(kitPath)
	if err != nil {
		t.Fatalf("reading the C10 chain kit: %v", err)
	}
	var kit struct {
		Cases []kitCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatalf("decoding the C10 chain kit: %v", err)
	}
	return kit.Cases
}

func currentOfKit(t *testing.T, raw json.RawMessage) Current {
	t.Helper()
	var payload bytes.Buffer
	if err := json.Compact(&payload, raw); err != nil {
		t.Fatal(err)
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(payload.Bytes(), &policy); err != nil {
		t.Fatal(err)
	}
	signed := chain.Signed{Digest: chain.DigestOf(payload.Bytes()), Payload: payload.Bytes()}
	return Current{Signed: signed, Policy: policy}
}

func runKitCase(t *testing.T, c *Chain, one kitCase) (time.Time, error) {
	t.Helper()
	current := currentOfKit(t, one.Current)
	if one.Kind == kindBreakGlass {
		glass, err := c.BreakGlass(current, []byte(one.Bundle), one.Now)
		return glass.BlockedUntil, err
	}
	_, err := c.Accept(current, []byte(one.Bundle), one.Now)
	return time.Time{}, err
}

func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// TestC10ChainKit runs every policy and break glass case of the C10 chain kit through Accept, BreakGlass and the shape
// rules, and each gives accept or exactly its named chain code. The release and approval cases are the release gate's.
//
// @obligation AC-1
func TestC10ChainKit(t *testing.T) {
	c := newChain(t)
	ran := 0
	for _, one := range readKit(t) {
		if one.Kind != kindPolicy && one.Kind != kindBreakGlass {
			continue
		}
		ran++
		t.Run(fmt.Sprintf("rule %d %s", one.Rule, one.Name), func(t *testing.T) {
			until, err := runKitCase(t, c, one)
			if got := codeOf(err); got != one.Code {
				t.Fatalf("got %q, want %q", got, one.Code)
			}
			if one.Verdict == "accept" && !one.Context.BlockedUntil.IsZero() && !until.Equal(one.Context.BlockedUntil) {
				t.Fatalf("production blocked until %v, want %v", until, one.Context.BlockedUntil)
			}
		})
	}
	if ran < 21 {
		t.Fatalf("ran %d policy cases of the kit, want at least 21", ran)
	}
}

// TestKitCodesAreChainCodes checks every code the kit expects of a policy is one of the frozen C10 chain codes.
func TestKitCodesAreChainCodes(t *testing.T) {
	for _, one := range readKit(t) {
		if (one.Kind == kindPolicy || one.Kind == kindBreakGlass) && one.Code != "" && !chain.IsChainCode(one.Code) {
			t.Errorf("case %s expects %q, not a C10 chain code", one.Name, one.Code)
		}
	}
}

func newChain(t *testing.T) *Chain {
	t.Helper()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestOwnCodesAreChainCodes checks every chain code this package refuses with is in the frozen list.
func TestOwnCodesAreChainCodes(t *testing.T) {
	own := []string{
		codeSignerOutside, codeSignaturesShort, codeSequenceSkipped, codePreviousWrong, codeExpiryTooLong,
		codeKeyRemoved, codeWideningOne, codeTestKeyChange, codeRemoveNeedsTwo, codeBreakGlassChain,
		codeStrictWithoutPresence, codePresenceKeysShort, codePersonUnbound, codeWebmailDomain, ciidentity.CodeNameOnly,
		ciidentity.CodeNotStaging,
	}
	own = append(own, contract.PolicyRuleCodes()...)
	for _, code := range chain.PolicyChainCodes() {
		if !slices.Contains(own, code) {
			t.Errorf("the chain code %s is never refused with here", code)
		}
	}
	if !slices.Contains(chain.ServerCodes(), codeBreakGlassHold) {
		t.Errorf("got no %s among the server codes", codeBreakGlassHold)
	}
}
