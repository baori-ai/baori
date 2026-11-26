package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The files of /var/task the projection is derived from (the B26 layout): the compiled plans, entries.json and
// tools.json.
const (
	plansFolder = "plans/"
	keyName     = "name"
	entriesFile = "entries.json"
	toolsFile   = "tools.json"
)

// errLayout marks an image whose /var/task lacks entries.json or tools.json.
var errLayout = errors.New("the image lacks entries.json or tools.json under /var/task; build it with baori build")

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
	agents, err := Derive(layout)
	if err != nil {
		return chain.Refuse(CodeProjectionDiffers)
	}
	var claimed struct {
		Agents json.RawMessage `json:"agents"`
	}
	if json.Unmarshal(want, &claimed) != nil || !sameJSON(agents, claimed.Agents) {
		return chain.Refuse(CodeProjectionDiffers)
	}
	return nil
}

// Derive is the projection's agents derived from /var/task by the rules of the projection kit
// (packages/contract/conformance/projection): one agent per compiled plan under plans/, sorted by name.
func Derive(layout chain.Layout) ([]any, error) {
	for _, name := range []string{entriesFile, toolsFile} {
		raw, ok := layout.Files[name]
		if !ok {
			return nil, errLayout
		}
		if _, err := readOrdered(raw); err != nil {
			return nil, err
		}
	}
	var agents []map[string]any
	for path, raw := range layout.Files {
		if !strings.HasPrefix(path, plansFolder) || !strings.HasSuffix(path, ".json") {
			continue
		}
		plan, err := readOrdered(raw)
		if err != nil {
			return nil, err
		}
		agents = append(agents, agentOf(asObject(plan)))
	}
	slices.SortFunc(agents, func(a, b map[string]any) int {
		return strings.Compare(jsString(a[keyName]), jsString(b[keyName]))
	})
	out := make([]any, 0, len(agents))
	for _, agent := range agents {
		out = append(out, agent)
	}
	return out, nil
}

func agentOf(plan object) map[string]any {
	steps := stepsOf(plan.get("steps"))
	tools := slices.DeleteFunc(slices.Clone(steps), func(step object) bool { return step.get("kind") != "tool" })
	manifest := asObject(plan.get("manifest"))
	agent := map[string]any{
		keyName:        plan.get("agent"),
		"module":       plan.get("module"),
		"steps":        len(steps),
		"job":          sentence(manifest.get("job")),
		"never":        sentences(manifest.get("never")),
		"tools":        toolsOf(tools),
		"hosts":        hostsOf(tools),
		"data_classes": classesOf(plan),
		"budget":       budgetOf(asObject(plan.get("budget"))),
		"approvals":    approvalsOf(steps),
		"connections":  connectionsOf(plan, tools),
	}
	if success := stringsOf(manifest.get("success")); len(success) > 0 {
		agent["success"] = sentence(strings.Join(success, " "))
	}
	return agent
}

// stepsOf lists every step object inside a node, nested ones included, each before the steps it holds: an object
// with a string id and a string kind.
func stepsOf(node any) []object {
	var out []object
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			out = append(out, stepsOf(item)...)
		}
	case object:
		_, id := value.get("id").(string)
		_, kind := value.get("kind").(string)
		if id && kind {
			out = append(out, value)
		}
		for _, one := range value {
			out = append(out, stepsOf(one.value)...)
		}
	}
	return out
}

func sameJSON(got any, want json.RawMessage) bool {
	left, err := json.Marshal(got)
	if err != nil {
		return false
	}
	return bytes.Equal(canonical(left), canonical(want))
}

func canonical(raw []byte) []byte {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	out, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return out
}
