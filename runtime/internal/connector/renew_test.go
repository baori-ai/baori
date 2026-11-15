package connector_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/events"
)

func annActor() events.Actor {
	return events.Actor{Kind: events.ActorKey, Name: "ann"}
}

func refusing(status func(int) int) *recorder {
	return &recorder{replies: func(_ *http.Request, index int) reply {
		return reply{status: status(index), headers: map[string]string{contentType: jsonType}, body: `{"files":[]}`}
	}}
}

func TestAC26AReadRefusedTwiceAfterItsOneRenewalEndsWithTheSignInSentence(t *testing.T) {
	doer := refusing(func(int) int { return http.StatusUnauthorized })
	calls := executor(doer)
	tokens := &held{}
	calls.Source.Tokens = tokens
	ctx := connector.WithActor(context.Background(), annActor())
	_, err := calls.Call(ctx, "drive/list-files", map[string]any{})
	if !errors.Is(err, connector.ErrSignIn) || !strings.Contains(err.Error(), "needs ann to sign in again: open "+
		"https://g/sign-in") {
		t.Fatalf("want the sign-in sentence with its address, got %v", err)
	}
	if len(doer.sent) != 2 || len(tokens.asked) != 3 {
		t.Fatalf("want one send, one renewal and one replay, got %d sends and %d asks", len(doer.sent),
			len(tokens.asked))
	}
}

func TestAC26AReadReplaysOnceWithTheRenewedTokenAndSucceeds(t *testing.T) {
	doer := refusing(func(index int) int {
		if index == 0 {
			return http.StatusUnauthorized
		}
		return http.StatusOK
	})
	calls := executor(doer)
	if _, err := calls.Call(connector.WithActor(context.Background(), annActor()), "drive/list-files",
		map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if len(doer.sent) != 2 {
		t.Fatalf("want the read replayed once, got %d sends", len(doer.sent))
	}
}

func personLive(t *testing.T) (*live, *held) {
	t.Helper()
	l := newLive(t, nil)
	connection := l.executor.Source.Table.Connections[payName]
	signIn := personSignIn()
	connection.SignIn, connection.Env = &signIn, nil
	l.executor.Source.Table.Connections[payName] = connection
	tokens := &held{}
	l.executor.Source.Tokens = tokens
	return l, tokens
}

func TestAC71AWriteRefusedWithA401IsRenewedButNotSentAgain(t *testing.T) {
	l, tokens := personLive(t)
	l.server.Script(vendortest.Answer{Status: http.StatusUnauthorized})
	_, err := l.run(connector.WithActor(context.Background(), annActor()), t, messageOut, map[string]any{textField: "hi"})
	if err == nil || !strings.Contains(err.Error(), "not sent again") || !isStated(err) {
		t.Fatalf("want the stated not-sent-again sentence, got %v", err)
	}
	if len(l.server.Seen()) != 1 || len(tokens.asked) != 2 || strings.Contains(err.Error(), mintedValue) {
		t.Fatalf("want one send and one renewal, got %d sends and %d asks", len(l.server.Seen()), len(tokens.asked))
	}
}

func TestAC26AToolReadIsReplayedOnceAndASecond401GivesTheSignInSentence(t *testing.T) {
	l, tokens := personLive(t)
	l.server.Script(vendortest.Answer{Status: http.StatusUnauthorized},
		vendortest.Answer{Status: http.StatusUnauthorized})
	_, err := l.run(connector.WithActor(context.Background(), annActor()), t, thingGet, map[string]any{"id": "a"})
	if err == nil || !strings.Contains(err.Error(), "needs ann to sign in again") {
		t.Fatalf("want the sign-in sentence, got %v", err)
	}
	if len(l.server.Seen()) != 2 || len(tokens.asked) != 3 {
		t.Fatalf("want one replay and one renewal, got %d sends and %d asks", len(l.server.Seen()), len(tokens.asked))
	}
	l.server.Script(vendortest.Answer{Status: http.StatusUnauthorized}, vendortest.Answer{Body: answerA})
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err != nil {
		t.Fatalf("a read renewed once must succeed on its replay, got %v", err)
	}
	tokens.refuse = errors.New("connection pay needs ann to sign in: open https://g/sign-in")
	l.server.Script(vendortest.Answer{Status: http.StatusUnauthorized})
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err == nil {
		t.Fatal("a refused renewal must end the call")
	}
}

func TestAC26ASourceReadSignedInTheQueryIsRenewedOnceAndARefusedRenewalStops(t *testing.T) {
	doer := refusing(func(index int) int {
		if index == 0 {
			return http.StatusUnauthorized
		}
		return http.StatusOK
	})
	calls := executor(doer)
	signIn := personSignIn()
	signIn.Query = "access_token"
	calls.Source.Table = driveTable(signIn)
	ctx := connector.WithActor(context.Background(), annActor())
	if _, err := calls.Call(ctx, listGrant, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	refusal := errors.New("connection drive needs ann to sign in: open https://g/sign-in")
	calls = executor(refusing(func(int) int { return http.StatusUnauthorized }))
	calls.Source.Tokens = &renewRefused{held: &held{}, err: refusal}
	if _, err := calls.Call(context.Background(), listGrant, map[string]any{}); err == nil ||
		err.Error() != refusal.Error() {
		t.Fatalf("want the renewal's refusal, got %v", err)
	}
}

type renewRefused struct {
	*held
	err error
}

func (r *renewRefused) Renew(ctx context.Context, _, _, _, _ string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "", r.err
}
