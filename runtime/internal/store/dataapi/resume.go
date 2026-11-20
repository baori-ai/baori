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

// resumeType is the __type the Data API returns while an Aurora Serverless cluster resumes from a pause.
const resumeType = "DatabaseResumingException"

// The retry of a resuming cluster: exponential backoff on a roughly 35 second budget. It is retry-safe only because
// the Data API cancels the statement before it runs, so no write is applied twice.
const (
	resumeBudget  = 35 * time.Second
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
	deadline := t.cfg.Clock.Now().Add(resumeBudget)
	for {
		status, data, err := t.post(ctx, path, body)
		if err != nil {
			return nil, err
		}
		if status == http.StatusOK {
			return data, nil
		}
		if status == http.StatusBadRequest && resuming(data) {
			if !t.cfg.Clock.Now().Before(deadline) {
				return nil, fmt.Errorf("%w: %s", ErrResuming, t.cfg.Database)
			}
			if slept := t.cfg.Clock.Sleep(ctx, wait); slept != nil {
				return nil, slept
			}
			wait = min(2*wait, resumeCeiling)
			continue
		}
		return nil, t.refusal(status, data)
	}
}

// resuming says whether an answer is the resuming error, from the __type of its body.
func resuming(data []byte) bool {
	return strings.Contains(codeOf(data), resumeType)
}

// refusal names the connection, the status and the error code, never the endpoint or a secret.
func (t *transport) refusal(status int, data []byte) error {
	return fmt.Errorf("the Data API store %s refused a statement with status %d (%s)", t.cfg.Database, status,
		codeOf(data))
}

// codeOf is the error code an answer names in the __type of its body, without its namespace prefix.
func codeOf(data []byte) string {
	var answer struct {
		Type string `json:"__type"`
	}
	if json.Unmarshal(data, &answer) != nil || answer.Type == "" {
		return "unknown"
	}
	return answer.Type[strings.LastIndex(answer.Type, "#")+1:]
}
