package mail_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const quoteSubject = "Your quote"

func (r *rig) call(name string, input map[string]any) (any, error) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(connector.WithOperation(context.Background(), "op-01"), 5*time.Second)
	defer cancel()
	live := &connector.Live{Mail: r.exec}
	return live.Call(ctx, r.tools.Tools[connection+"/"+name], input)
}

func sendInput() map[string]any {
	return map[string]any{"to": []any{adaAddress}, subjectField: quoteSubject, fieldBody: "Here is the quote."}
}

func TestAC32ALiveSendMailAnswersEveryDeclaredFieldAndPassesTheDeclaredOutputCheck(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	answer, err := r.call("send-mail", sendInput())
	if err != nil {
		t.Fatalf("the live answer matches the declared output, got %v", err)
	}
	got, _ := answer.(map[string]any)
	if got[fromField] != fixedFrom || stringOf(got["to"]) != `["`+adaAddress+`"]` || got[subjectField] != quoteSubject ||
		got["sentAt"] != "2026-11-15T10:00:00Z" || !strings.HasSuffix(got["id"].(string), "@example.com>") {
		t.Fatalf("send-mail answers id, from, to, subject and sentAt from the guard's clock, got %v", got)
	}
}

func TestAC32AMailAnswerThatDoesNotMatchItsDeclaredOutputIsRefusedAsUnknown(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	storeTwo(r.fixture)
	search := r.tools.Tools[connection+"/search-mail"]
	search.Output = json.RawMessage(`{"type":"object","required":["cursor"]}`)
	r.tools.Tools[connection+"/search-mail"] = search
	answer, err := r.call("search-mail", map[string]any{})
	var failure *connector.Failure
	if !errors.Is(err, connector.ErrAnswer) || errors.As(err, &failure) || answer != nil {
		t.Fatalf("a mail answer off its declared output is refused, got %v and %v", answer, err)
	}
}

func TestAPermanentRefusalAfterDataIsAStatedFailureAndATransientOneStaysUnknown(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{DataReply: "554 5.7.1 message refused"})
	_, err := r.run("send-mail", sendInput())
	stating(t, err, "refused the message, so it was not sent")
	r = implicitRig(t, vendortest.MailScript{DataReply: "451 4.3.0 try again later"})
	_, err = r.run("send-mail", sendInput())
	var failure *connector.Failure
	if err == nil || errors.As(err, &failure) || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("a 4xx after DATA leaves the outcome unknown, a plain error that parks, got %v", err)
	}
}

func TestASearchAnswerThatIsNotAPlainUIDIsRefusedAndNothingIsFetched(t *testing.T) {
	for _, answered := range []string{"1:*", "*", "1,2", "0", "x"} {
		r := implicitRig(t, vendortest.MailScript{SearchAnswer: answered})
		storeTwo(r.fixture)
		_, err := r.run("search-mail", map[string]any{})
		stating(t, err, "not a message id, so nothing was fetched")
		if slices.ContainsFunc(r.fixture.Commands(), func(line string) bool { return strings.Contains(line, "FETCH") }) {
			t.Fatalf("%s: no FETCH was sent, got %q", answered, r.fixture.Commands())
		}
	}
}
