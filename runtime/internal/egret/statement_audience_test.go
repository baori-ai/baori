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
// AC-70: an expected audience missing its server or its project fails closed: nothing verifies against it.
func TestAC70AnUnsetExpectedAudienceFailsClosed(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	raw := statementAt(t, doc, kidEgret1, now.Add(-time.Minute), 1)
	for name, expected := range map[string]StatementAudience{
		"nothing set": {},
		"no server":   {Project: audienceHere().Project},
		"no project":  {Server: audienceHere().Server},
	} {
		if _, _, err := VerifyStatementFor(pinned, expected, raw, now); !errors.Is(err, ErrStatementAudience) {
			t.Fatalf("%s: got %v, want statement-audience-mismatch", name, err)
		}
	}
}
