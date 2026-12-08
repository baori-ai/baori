package tickets_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

const verifyStep = "verify"

func TestAC117AMintedTicketOpensOnTheFrontDoorUntilItsDeadline(t *testing.T) {
	address := tickets.Mint(keys(t).Ticket, "https://door.example/", ref())
	if !strings.HasPrefix(address, "https://door.example/tickets/") {
		t.Fatalf("the ticket is not on the front door: %s", address)
	}
	token := strings.TrimPrefix(address, "https://door.example/tickets/")
	opened, err := tickets.Open(keys(t).Ticket, token, now().Add(time.Hour-time.Second))
	if err != nil || opened.RunID != "run_1" || opened.Path != verifyStep || opened.Attempt != 1 ||
		!opened.Deadline.Equal(ref().Deadline) {
		t.Fatalf("one second before the deadline the ticket opened %+v %v", opened, err)
	}
	if _, err := tickets.Open(keys(t).Ticket, token, now().Add(time.Hour)); !errors.Is(err, tickets.ErrExpired) {
		t.Errorf("at the deadline the ticket gave %v", err)
	}
}

func TestAC117ABadOrAlteredTokenOrAnotherKeyOpensNothing(t *testing.T) {
	token := tickets.Token(keys(t).Ticket, ref())
	body, signature, _ := strings.Cut(token, ".")
	other := tickets.Ref{RunID: "run_2", Path: verifyStep, Attempt: 1, Deadline: ref().Deadline}
	altered := tickets.Token(keys(t).Ticket, other)
	alteredBody, _, _ := strings.Cut(altered, ".")
	unsigned := base64.RawURLEncoding.EncodeToString([]byte(`{"r":"","p":"","a":0,"d":0}`))
	for name, bad := range map[string]string{
		"empty": "", "no signature": body, "truncated": token[:len(token)-3], "altered ref": alteredBody + "." + signature,
		"sign-in key":    tickets.Token(keys(t).SignIn, ref()),
		"not base64":     "%%%." + signature,
		"empty ref":      tickets.Token(keys(t).Ticket, tickets.Ref{}),
		"not json":       tickets.SignedOver(keys(t).Ticket, "bm90IGpzb24"),
		"blank fields":   tickets.SignedOver(keys(t).Ticket, unsigned),
		"not base64 ref": tickets.SignedOver(keys(t).Ticket, "%%%"),
		"bad signature":  body + ".%%%",
	} {
		if _, err := tickets.Open(keys(t).Ticket, bad, now()); !errors.Is(err, tickets.ErrUnknown) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func now() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }

func keys(tb testing.TB) memory.Keys {
	tb.Helper()
	return memorytest.Derive(tb, []byte("root secret of the guard, 32 bytes"))
}

func ref() tickets.Ref {
	return tickets.Ref{RunID: "run_1", Path: verifyStep, Attempt: 1, Deadline: now().Add(time.Hour)}
}
