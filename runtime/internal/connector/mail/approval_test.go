package mail_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

// @obligation AC-91
func TestAnApprovalEmailGoesThroughTheCustomersMailConnection(t *testing.T) {
	r := implicitRig(t, vendortest.MailScript{})
	approvals := mail.Approvals{Executor: r.exec, Tool: r.tools.Tools[connection+"/"+sendTool]}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := approvals.Send(ctx, adaAddress, "An approval is waiting in refund", "Open the link.\n")
	if err != nil {
		t.Fatal(err)
	}
	sent := r.fixture.Deliveries()
	if len(sent) != 1 || !strings.HasPrefix(sent[0].From, "FROM:<"+fixedFrom+">") ||
		!strings.Contains(sent[0].Data, "Message-ID: <approval-") ||
		!strings.Contains(sent[0].Data, "An approval is waiting in refund") {
		t.Fatalf("the approval email was sent as %+v", sent)
	}
	named := connector.WithOperation(ctx, "op-approval-2")
	if err := approvals.Send(named, adaAddress, "s", "b"); err != nil {
		t.Fatal(err)
	}
	if sent := r.fixture.Deliveries(); !strings.Contains(sent[1].Data, "Message-ID: <op-approval-2@") {
		t.Fatalf("the operation was not the message id: %+v", sent[1])
	}
	other := mail.Approvals{Executor: r.exec, Tool: connections.Tool{Connection: "crm", Name: sendTool}}
	if err := other.Send(ctx, adaAddress, "s", "b"); err == nil {
		t.Fatal("a tool of another connection sent mail")
	}
}
