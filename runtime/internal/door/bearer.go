package door

import (
	"context"
	"strings"
)

// The headers a repeatable call is named and answered with.
const (
	IdempotencyKey = "Idempotency-Key"
	Replayed       = "Idempotent-Replayed"
)

// Bearer reads the key from an Authorization header value, the only place a key is taken from. The scheme is matched
// without regard to case, as HTTP says.
func Bearer(authorization string) string {
	scheme, value, found := strings.Cut(strings.TrimSpace(authorization), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(value)
}

// OperatorOnly says whether a path is one a key without operator never passes.
func OperatorOnly(path string) bool {
	return path == "/api/reload" || path == "/api/workers"
}

// AgentPrefix starts the name of the key a call between agents enters the front door with, once the peers route has
// checked the caller's signature, its nonce and the who-may-call-whom list. The prefix is reserved: a key named with it
// passes the door only on a call the peers route landed in this process, and that route lands only with such a key.
const AgentPrefix = "agent-"

type agentCall struct{}

// WithAgentCall marks a request context as a call the peers route verified and lands on the front door in this
// process. Nothing outside the process can set it.
func WithAgentCall(ctx context.Context) context.Context {
	return context.WithValue(ctx, agentCall{}, true)
}

// AgentCall says whether a request context was marked by WithAgentCall.
func AgentCall(ctx context.Context) bool {
	marked, _ := ctx.Value(agentCall{}).(bool)
	return marked
}

// CallerAgent is the caller kind of a verified call between agents.
const CallerAgent = "agent"

// CallerKind is the kind of caller a passed verdict names: agent for the key a verified call between agents enters
// with, otherwise the actor's kind.
func (v Verdict) CallerKind() string {
	if strings.HasPrefix(v.Key.Name, AgentPrefix) {
		return CallerAgent
	}
	return v.Actor.Kind
}
