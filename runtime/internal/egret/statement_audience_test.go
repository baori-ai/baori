package egret

import (
	"crypto"
	"errors"
	"testing"
	"time"
)

// audienceHere is the audience statementAt addresses.
func audienceHere() StatementAudience {
	return StatementAudience{Project: "P-01M89HTRXP29V1Q0SWGP814FR5", Server: "server-1"}
}

// @obligation AC-70
// AC-70: a statement for this server and project verifies; one for another server or another project is refused
// statement-audience-mismatch, even when it is signed and in its window.
func TestAC70AStatementForAnotherServerOrProjectIsRefused(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	raw := statementAt(t, doc, kidEgret1, now.Add(-time.Minute), 1)
	if _, _, err := VerifyStatementFor(pinned, audienceHere(), raw, now); err != nil {
		t.Fatalf("got %v, want the statement for this server to verify", err)
	}
	for name, expected := range map[string]StatementAudience{
		"another server":  {Project: audienceHere().Project, Server: "server-2"},
		"another project": {Project: "P-OTHER", Server: audienceHere().Server},
	} {
		_, _, err := VerifyStatementFor(pinned, expected, raw, now)
		if !errors.Is(err, ErrStatementAudience) || codeOf(err) != "statement-audience-mismatch" {
			t.Fatalf("%s: got %v, want statement-audience-mismatch", name, err)
		}
	}
}

// @obligation AC-70
// AC-70: an expected audience with no server fails closed: nothing verifies against it, whatever project it names.
func TestAC70AnUnsetExpectedAudienceFailsClosed(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	raw := statementAt(t, doc, kidEgret1, now.Add(-time.Minute), 1)
	for name, expected := range map[string]StatementAudience{
		"nothing set": {},
		"no server":   {Project: audienceHere().Project},
	} {
		if _, _, err := VerifyStatementFor(pinned, expected, raw, now); !errors.Is(err, ErrStatementAudience) {
			t.Fatalf("%s: got %v, want statement-audience-mismatch", name, err)
		}
	}
}

// @obligation AC-70
// AC-70: the server is always compared, the project only once the server has one. With no trust policy (no expected
// project) a statement for this server verifies whatever project it names, and one for another server is still
// refused; once a policy names a project, a statement for another project is refused.
func TestAC70TheServerIsAlwaysComparedAndTheProjectOnlyOnceAPolicyNamesOne(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	raw := statementAt(t, doc, kidEgret1, now.Add(-time.Minute), 1)
	noPolicy := StatementAudience{Server: audienceHere().Server}
	if _, _, err := VerifyStatementFor(pinned, noPolicy, raw, now); err != nil {
		t.Fatalf("no policy: got %v, want the statement for this server to verify", err)
	}
	for name, expected := range map[string]StatementAudience{
		"no policy, another server": {Server: "server-2"},
		"policy, another project":   {Project: "P-OTHER", Server: audienceHere().Server},
	} {
		if _, _, err := VerifyStatementFor(pinned, expected, raw, now); !errors.Is(err, ErrStatementAudience) {
			t.Fatalf("%s: got %v, want statement-audience-mismatch", name, err)
		}
	}
	if !noPolicy.Names(StatementAudience{Server: audienceHere().Server}) ||
		noPolicy.Names(StatementAudience{Project: audienceHere().Project}) {
		t.Fatal("Names must match on the server alone when no project is expected")
	}
}
