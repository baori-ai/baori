package egret

import (
	"strings"
	"testing"
)

// @obligation AC-6
// AC-6: a report with an extra field is refused, a failure is a code rather than text, every state-changing call
// carries an idempotency key and the contract version, and a body over the size limit is refused (INV-5).
func TestAc6RefusesAnExtraField(t *testing.T) {
	good := `{"environment":"production","release":"r1","health":"ok","at":10}`
	if _, err := ReadObserved([]byte(good)); err != nil {
		t.Fatalf("a well-formed report was refused: %v", err)
	}
	extra := `{"environment":"production","release":"r1","health":"ok","at":10,"secret":"leak"}`
	if _, err := ReadObserved([]byte(extra)); err == nil {
		t.Fatalf("a report with an extra field was accepted")
	}
}

// @obligation AC-6
// AC-6: a failure is a code, not free text; text with a space is refused.
func TestAc6FailureIsACodeNotText(t *testing.T) {
	if (ObservedState{Failure: "image_pull_backoff"}).Valid() != nil {
		t.Fatalf("a short code was refused")
	}
	if (ObservedState{Failure: "the image could not be pulled"}).Valid() == nil {
		t.Fatalf("free text passed as a failure")
	}
}

// @obligation AC-6
// AC-6: a call needs an idempotency key, the contract version and a body under the size limit.
func TestAc6CallNeedsKeyVersionAndSize(t *testing.T) {
	ok := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("x")}
	if err := ok.Valid(); err != nil {
		t.Fatalf("a good call was refused: %v", err)
	}
	if (Call{ContractVersion: ContractVersion, Body: []byte("x")}).Valid() == nil {
		t.Fatalf("a call with no idempotency key passed")
	}
	if (Call{IdempotencyKey: "k", ContractVersion: "99", Body: []byte("x")}).Valid() == nil {
		t.Fatalf("a call with the wrong contract version passed")
	}
	big := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte(strings.Repeat("a", MaxBody+1))}
	if big.Valid() == nil {
		t.Fatalf("a call over the size limit passed")
	}
}

// @obligation AC-14
// AC-14: every observed-state field must match its fixed code, number, identifier or time pattern, so a free-form value
// in any field, a health code off the closed set, a negative number or a time before the epoch is refused.
func TestAc14RefusesAnyFreeFormField(t *testing.T) {
	good := ObservedState{Environment: "production", Release: "r1", Health: HealthOK, ConfigVersion: "v3", At: 10}
	if err := good.Valid(); err != nil {
		t.Fatalf("a codes-and-numbers report was refused: %v", err)
	}
	bad := map[string]ObservedState{
		"environment": {Environment: "acme corp secrets", Health: HealthOK},
		"release":     {Release: "release one", Health: HealthOK},
		"config":      {ConfigVersion: "the config for acme", Health: HealthOK},
		"health":      {Health: "running fine"},
		"number":      {Health: HealthOK, Runs: -1},
		"time":        {Health: HealthOK, At: -5},
	}
	for field, report := range bad {
		if report.Valid() == nil {
			t.Fatalf("a free-form %s field was accepted", field)
		}
	}
}

func TestReadObservedRefusesLongFailure(t *testing.T) {
	report := ObservedState{Failure: strings.Repeat("a", 65)}
	if report.Valid() == nil {
		t.Fatalf("an over-long failure code passed")
	}
}

func TestReadObservedRefusesTextFailure(t *testing.T) {
	report := `{"environment":"p","failure":"could not pull","at":1}`
	if _, err := ReadObserved([]byte(report)); err == nil {
		t.Fatalf("a text failure passed ReadObserved")
	}
}
