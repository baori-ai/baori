package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The routes of a held context: give the worker a run's context once, and drop a run's contexts when its drive ends.
const (
	holdPath = "/context"
	dropPath = "/context/drop"
)

// contextUnknownKey marks the worker's answer to a call naming a context it does not hold.
const contextUnknownKey = "contextUnknown"

// Hold gives the worker a run's context once, for the item calls that name its digest.
func (c *Client) Hold(ctx context.Context, req wire.HoldRequest) (wire.HoldResponse, error) {
	var resp wire.HoldResponse
	err := c.post(ctx, call{path: holdPath, body: req, into: &resp})
	return resp, err
}

// Drop tells the worker a run's drive ended, so it drops the contexts it holds for that run.
func (c *Client) Drop(ctx context.Context, req wire.DropRequest) (wire.DropResponse, error) {
	var resp wire.DropResponse
	err := c.post(ctx, call{path: dropPath, body: req, into: &resp})
	return resp, err
}

// contextUnknown tells the worker's answer that it holds no context for the run and digest a call named: a 409 whose
// body is {"contextUnknown": true}. The worker ran nothing.
func contextUnknown(status int, answer []byte) error {
	var head map[string]json.RawMessage
	unknown := status == http.StatusConflict && json.Unmarshal(answer, &head) == nil &&
		string(head[contextUnknownKey]) == "true"
	if !unknown {
		return nil
	}
	return fmt.Errorf("the worker holds no context for this call: %w", wire.ErrContextUnknown)
}
