package mail_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

func implicitRig(t *testing.T, script vendortest.MailScript) *rig {
	t.Helper()
	script.SMTP, script.IMAP = connections.TLSImplicit, connections.TLSImplicit
	return newRig(t, endpoints(connections.TLSImplicit, connections.TLSImplicit), script)
}

func stating(t *testing.T, err error, words string) {
	t.Helper()
	var failure *connector.Failure
	if !errors.As(err, &failure) || !strings.Contains(err.Error(), words) {
		t.Fatalf("want a stated failure naming %q, got %v", words, err)
	}
}

func TestATooltheMailExecutorDoesNotKnowIsRefusedWithItsSentence(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	other := connections.Tool{Connection: "crm", Source: connections.SourcePackage, Name: "list"}
	if r.exec.Handles(other) || r.exec.Expresses(other) == nil {
		t.Fatal("a tool of a connection that is not a mail connection is not handled")
	}
	unknown := connections.Tool{Connection: connection, Source: connections.SourcePackage, Name: "delete-mail"}
	_, err := r.exec.Run(context.Background(), unknown, map[string]any{})
	stating(t, err, "not a mail tool")
}

func TestASendWithNoCredentialsOrARefusedInputIsAStatedFailureThatSendsNothing(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	_, err := r.run("send-mail", map[string]any{"to": adaAddress})
	stating(t, err, "schema refuses")
	r.exec.Source.Env = nil
	r.exec.Now = nil
	_, err = r.run("send-mail", map[string]any{"to": []any{adaAddress}, subjectField: "Hi", fieldBody: "Yo"})
	stating(t, err, "needs its username and password")
	if len(r.fixture.Deliveries()) != 0 {
		t.Fatal("nothing was sent")
	}
}

func TestARefusedSignInIsStatedOnBothServersAndNothingIsSent(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{RefuseSignIn: true})
	_, err := r.run("send-mail", map[string]any{"to": []any{adaAddress}, subjectField: "Hi", fieldBody: "Yo"})
	stating(t, err, "refused the username and password")
	_, err = r.run("search-mail", map[string]any{})
	stating(t, err, "refused the username and password")
	if len(r.fixture.Deliveries()) != 0 {
		t.Fatal("nothing was sent")
	}
}

func TestSearchFieldsAreWrittenAsPlainSearchKeysAndRawSyntaxCannotEndTheCommand(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	storeTwo(r.fixture)
	listed, err := r.run("search-mail", map[string]any{
		subjectField: `Quote "now"`, "since": "2026-11-01", "before": "2026-11-16", "limit": float64(1),
	})
	if err != nil || len(listed.(map[string]any)["messages"].([]any)) != 1 {
		t.Fatalf("one message at most, got %v and %v", listed, err)
	}
	commands := strings.Join(r.fixture.Commands(), "\n")
	if !strings.Contains(commands, `UID SEARCH SUBJECT "Quote \"now\"" SINCE 1-Nov-2026 BEFORE 16-Nov-2026`) {
		t.Fatalf("the keys are quoted and dated, got %q", commands)
	}
	_, err = r.run("search-mail", map[string]any{fromField: "ada\r\nb1 STORE 1 +FLAGS (\\Deleted)"})
	stating(t, err, "line break")
	_, err = r.run("search-mail", map[string]any{"since": "last week"})
	stating(t, err, "not a date")
	if len(r.fixture.Flagged()) != 0 {
		t.Fatal("no flag changed")
	}
}

func TestReadMailRefusesAnIdSearchDidNotGiveAndAMessageThatIsNotThere(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	_, err := r.run("read-mail", map[string]any{"id": "1 (FLAGS)"})
	stating(t, err, "not a message id")
	_, err = r.run("read-mail", map[string]any{"id": "77"})
	stating(t, err, "no message has the id 77")
}

func TestANonASCIIPasswordIsRefusedBeforeLoginOverIMAP(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	r.exec.Source.Env = func(key string) string { return map[string]string{userKey: "ü", passwordKey: "p"}[key] }
	_, err := r.run("search-mail", map[string]any{})
	stating(t, err, "username cannot be sent")
	r.exec.Source.Env = func(key string) string { return map[string]string{userKey: "u", passwordKey: "ü"}[key] }
	_, err = r.run("search-mail", map[string]any{})
	stating(t, err, "password cannot be sent")
}

func TestAComposedMessageWithALineBreakInItsSubjectIsRefusedBeforeAnyConnection(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	injected := map[string]any{"to": []any{adaAddress}, subjectField: "Hi\r\nBcc: x@y.z", fieldBody: "Yo"}
	_, err := r.run("send-mail", injected)
	stating(t, err, "line break")
	if len(r.fixture.Auths()) != 0 {
		t.Fatal("no connection was made")
	}
}

func TestAnExecutorWithNoClockOrLoggerStillSendsAndReads(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	r.exec.Now, r.exec.Source.Logger = nil, nil
	storeTwo(r.fixture)
	sent := map[string]any{"to": []any{adaAddress}, subjectField: "Hi", fieldBody: "Yo"}
	if _, err := r.run("send-mail", sent); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run("search-mail", map[string]any{fromField: "nobody@example.com"}); err != nil {
		t.Fatal(err)
	}
}
