package mail

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

// Runner runs one mail tool: the executor, or what stands in front of it on a test environment.
type Runner interface {
	Run(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// Approvals sends approval emails through the customer's own mail connection, with its send-mail tool, from the
// connection's fixed address: the runtime sends them, never Egret. It satisfies outbox.Sender.
type Approvals struct {
	Executor Runner
	Tool     connections.Tool
}

// Send sends one plain text message to one address. The message id is the operation of the context, or a fresh one
// when the context carries none.
func (a Approvals) Send(ctx context.Context, to, subject, body string) error {
	if connector.OperationOf(ctx) == "" {
		buffer := make([]byte, 12)
		_, _ = rand.Read(buffer)
		ctx = connector.WithOperation(ctx, "approval-"+hex.EncodeToString(buffer))
	}
	_, err := a.Executor.Run(ctx, a.Tool, map[string]any{"to": []any{to}, fieldSubject: subject, "body": body})
	return err
}
