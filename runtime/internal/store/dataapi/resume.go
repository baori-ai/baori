package dataapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// resumeType is the error code the Data API returns while an Aurora Serverless cluster resumes from a pause.
const resumeType = "DatabaseResumingException"

// unknownCode is the code an answer reads as when neither its error type header nor its body names one.
const unknownCode = "unknown"

// The retry of a resuming cluster: exponential backoff within Config.ResumeBudget, DefaultResumeBudget unless the
// connection sets resumeBudgetSeconds. It is retry-safe only because the Data API cancels the statement before it
// runs, so no write is applied twice.
const (
	resumeInitial = time.Second
	resumeCeiling = 8 * time.Second
)

// ErrUnreachable marks a cluster the driver could not reach, named by its connection alone.
var ErrUnreachable = errors.New("the Data API store cannot be reached")

// ErrResuming marks a cluster still resuming when the retry budget ran out.
var ErrResuming = errors.New("the Data API store was resuming and did not answer within the retry budget")

// call sends one action on the injectable clock. It retries a DatabaseResumingException within the resume budget, a
// request that never left, and, when replay says the action is a read or a BeginTransaction, a 503 or 504, the last
// two under the try cap. A write whose answer was lost is never sent again.
func (t *transport) call(ctx context.Context, path string, body []byte, replay bool) ([]byte, error) {
	wait := resumeInitial
	first := t.cfg.Clock.Now()
	deadline := first.Add(t.cfg.ResumeBudget)
	tries := 1
	for {
		answer, err := t.post(ctx, path, body)
		if err != nil {
			if t.resend(ctx, err, replay, &tries, first) {
				continue
			}
			return nil, lost(err)
		}
		if answer.status == http.StatusOK {
			return answer.body, nil
		}
		if replay && transient(answer) && t.again(ctx, &tries, first) {
			continue
		}
		if !resuming(answer) {
			return nil, t.refusal(answer)
		}
		if err := t.waitResume(ctx, deadline, wait); err != nil {
			return nil, err
		}
		wait = min(2*wait, resumeCeiling)
	}
}

// waitResume sleeps one resume step, or says the budget ran out.
func (t *transport) waitResume(ctx context.Context, deadline time.Time, wait time.Duration) error {
	if !t.cfg.Clock.Now().Before(deadline) {
		return fmt.Errorf("%w: %s", ErrResuming, t.cfg.Database)
	}
	return t.cfg.Clock.Sleep(ctx, wait)
}

// resuming says whether an answer is the resuming error: a 400 whose code is exactly DatabaseResumingException.
func resuming(answer reply) bool {
	return answer.status == http.StatusBadRequest && codeOf(answer.errorType, answer.body) == resumeType
}

// refusal names the connection, the status and the error code, never the endpoint, a secret or the answer's message,
// which names the Aurora instance.
func (t *transport) refusal(answer reply) error {
	return fmt.Errorf("the Data API store %s refused a statement with status %d (%s)", t.cfg.Database, answer.status,
		codeOf(answer.errorType, answer.body))
}

// codeOf is the error code an answer names: the X-Amzn-Errortype header first, as real AWS sends it, else the __type
// of its body, as the local emulator sends it. Either is cut at the first ":" and keeps the part after the last "#",
// so a header naming the code then a colon and AWS's namespace, and a body type of "com.amazon.rds#" and the code,
// both read as the bare code. An answer that names neither reads as unknown.
func codeOf(header string, body []byte) string {
	found := header
	if found == "" {
		var answer struct {
			Type string `json:"__type"`
		}
		if json.Unmarshal(body, &answer) == nil {
			found = answer.Type
		}
	}
	found, _, _ = strings.Cut(found, ":")
	found = found[strings.LastIndex(found, "#")+1:]
	if found == "" {
		return unknownCode
	}
	return found
}
