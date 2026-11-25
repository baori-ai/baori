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

// call sends one action, retrying only the DatabaseResumingException within the budget on the injectable clock.
func (t *transport) call(ctx context.Context, path string, body []byte) ([]byte, error) {
	wait := resumeInitial
	deadline := t.cfg.Clock.Now().Add(t.cfg.ResumeBudget)
	for {
		answer, err := t.post(ctx, path, body)
		if err != nil {
			return nil, err
		}
		if answer.status == http.StatusOK {
			return answer.body, nil
		}
		if resuming(answer) {
			if !t.cfg.Clock.Now().Before(deadline) {
				return nil, fmt.Errorf("%w: %s", ErrResuming, t.cfg.Database)
			}
			if slept := t.cfg.Clock.Sleep(ctx, wait); slept != nil {
				return nil, slept
			}
			wait = min(2*wait, resumeCeiling)
			continue
		}
		return nil, t.refusal(answer)
	}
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
