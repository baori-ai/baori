package gate

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const chainKit = "../../../../packages/contract/conformance/c10-chain/cases.json"

type chainCase struct {
	Name    string          `json:"name"`
	Rule    int             `json:"rule"`
	Kind    string          `json:"kind"`
	Now     time.Time       `json:"now"`
	Current json.RawMessage `json:"current"`
	Bundle  string          `json:"bundle"`
	Verdict string          `json:"verdict"`
	Code    string          `json:"code"`
	Context struct {
		Application string `json:"application"`
		Environment string `json:"environment"`
		Last        int64  `json:"last_production_sequence"`
	} `json:"context"`
}

func readChainKit(t *testing.T) []chainCase {
	t.Helper()
	raw, err := os.ReadFile(chainKit)
	if err != nil {
		t.Fatalf("reading the C10 chain kit: %v", err)
	}
	var kit struct {
		Cases []chainCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	var out []chainCase
	for _, one := range kit.Cases {
		if one.Kind == "release" || one.Kind == "approval" {
			out = append(out, one)
		}
	}
	return out
}

func kitGate(t *testing.T, one chainCase) (*Gate, chain.Signed) {
	t.Helper()
	var payload bytes.Buffer
	if err := json.Compact(&payload, one.Current); err != nil {
		t.Fatal(err)
	}
	current := chain.Signed{Digest: chain.DigestOf(payload.Bytes()), Payload: payload.Bytes()}
	ledger, err := OpenLedger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gate, err := New(Options{
		Application: one.Context.Application, Environment: one.Context.Environment,
		Policies: &memStore{history: []chain.Signed{current}}, Ledger: ledger, Clock: func() time.Time { return one.Now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return gate, current
}

func runChainCase(t *testing.T, one chainCase) error {
	t.Helper()
	gate, current := kitGate(t, one)
	bundle := []byte(one.Bundle)
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if one.Kind == "approval" {
		var statement contract.ApprovalStatement
		if err := json.Unmarshal(payload, &statement); err != nil {
			t.Fatal(err)
		}
		in, ok, err := gate.chain.CurrentOf([]chain.Signed{current})
		if err != nil || !ok {
			t.Fatalf("reading the kit policy: %v", err)
		}
		_, err = gate.approve(statementInput{
			bundle: bundle, current: in, release: string(statement.Releases[0]),
			train: train{Sequence: one.Context.Last}, now: one.Now,
		})
		return err
	}
	rel, err := readRelease(desiredOf(one.Context.Environment, payload, bundle, ""), bundle)
	if err != nil {
		return err
	}
	pols, err := gate.policiesOf(rel.doc)
	if err != nil {
		return err
	}
	_, err = gate.staging(rel, pols, record{})
	return err
}

// @obligation AC-30
// @obligation AC-31
// @obligation AC-53
// TestC10ReleaseAndApprovalKit proves the Go release gate gives each of the 10 release and approval cases of the C10
// chain kit (packages/contract/conformance/c10-chain) its verdict: a test key releases to staging, a key outside the
// policy and a test key for a strict environment are refused, an approval and a train are accepted, and a replayed,
// expired, other-environment, other-policy and test-key approval are refused with their codes.
func TestC10ReleaseAndApprovalKit(t *testing.T) {
	cases := readChainKit(t)
	if len(cases) != 10 {
		t.Fatalf("got %d release and approval cases, want 10", len(cases))
	}
	for _, one := range cases {
		t.Run(fmt.Sprintf("rule %d %s", one.Rule, one.Name), func(t *testing.T) {
			want := one.Code
			if one.Verdict == "accept" {
				want = admitted
			}
			wantCode(t, one.Name, runChainCase(t, one), want)
		})
	}
}
