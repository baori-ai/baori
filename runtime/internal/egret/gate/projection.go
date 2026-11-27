package gate

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate/projection"
)

// projected re-derives the projection from the image that runs, through the LayoutReader, and refuses any difference
// from the projection the release carries with release-projection-differs. An image that cannot be read now is tried
// again on the next sync.
func (g *Gate) projected(ctx context.Context, image string, want json.RawMessage) error {
	if g.opts.Layout == nil {
		return chain.Refuse(CodeProjectionDiffers)
	}
	layout, err := g.opts.Layout.Read(ctx, image)
	if err != nil {
		return fmt.Errorf("reading /var/task of the image: %w", err)
	}
	agents, err := projection.Derive(layout)
	if err != nil {
		return chain.Refuse(CodeProjectionDiffers)
	}
	var claimed struct {
		Agents json.RawMessage `json:"agents"`
	}
	if json.Unmarshal(want, &claimed) != nil || !projection.SameJSON(agents, claimed.Agents) {
		return chain.Refuse(CodeProjectionDiffers)
	}
	return nil
}
