package gate

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate/projection"
)

// refundLayout is the /var/task of an image holding the one compiled plan of the refund agent.
func refundLayout() chain.Layout {
	return chain.Layout{Files: map[string][]byte{
		projection.EntriesFile: []byte(`{}`), projection.ToolsFile: []byte(`{}`),
		projection.PlansFolder + "refund.json": []byte(`{"agent":"refund","manifest":{"job":"Refund"},"steps":[` +
			`{"id":"s","kind":"tool","tool":"pay","connection":"bank"}]}`),
	}}
}

// @obligation AC-30
// TestProjectionOfAnImageThatDiffers proves the gate refuses with release-projection-differs an image whose layout
// changes an agent, lacks entries.json or tools.json, or holds a plan that is not JSON, and that it reads the image
// it runs: the target image for an image target.
func TestProjectionOfAnImageThatDiffers(t *testing.T) {
	agents, err := projection.Derive(refundLayout())
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(map[string]any{"agents": agents})
	if err != nil {
		t.Fatal(err)
	}
	changed := refundLayout()
	changed.Files[projection.PlansFolder+"refund.json"] = []byte(`{"agent":"refund","steps":[]}`)
	broken := refundLayout()
	broken.Files[projection.PlansFolder+"refund.json"] = []byte(`{"agent":`)
	twice := refundLayout()
	twice.Files[projection.PlansFolder+"refund.json"] = []byte(`{} {}`)
	noTools := refundLayout()
	delete(noTools.Files, projection.ToolsFile)
	cases := map[string]struct {
		layout chain.Layout
		want   string
	}{
		"the image layout":  {refundLayout(), admitted},
		"a changed agent":   {changed, CodeProjectionDiffers},
		"a broken plan":     {broken, CodeProjectionDiffers},
		"two values in one": {twice, CodeProjectionDiffers},
		"no tools.json":     {noTools, CodeProjectionDiffers},
	}
	for name, one := range cases {
		w := newWorld(t, staging, nil)
		w.layout.files = one.layout.Files
		wantCode(t, name, w.admit(w.release(rel{projection: string(want)}), imageA, nil, w.ring.a), one.want)
		if w.layout.read[0] != "registry.example/acme/refund@"+imageA {
			t.Fatalf("%s: read %v, want the target image", name, w.layout.read)
		}
	}
}

// @obligation AC-30
// TestProjectionOfAnImageThatCannotBeRead proves an image that cannot be read now is tried again with no code, and a
// gate with no layout reader refuses with release-projection-differs.
func TestProjectionOfAnImageThatCannotBeRead(t *testing.T) {
	w := newWorld(t, staging, nil)
	w.layout.err = errors.New("the engine is restarting")
	if err := w.admit(w.release(rel{}), imageA, nil, w.ring.a); err == nil || codeOf(err) != "" {
		t.Fatalf("got %v, want an error with no code", err)
	}
	w.gate.opts.Layout = nil
	wantCode(t, "no layout reader", w.admit(w.release(rel{}), imageA, nil, w.ring.a), CodeProjectionDiffers)
	if err := (&Gate{}).projected(context.Background(), "", nil); codeOf(err) != CodeProjectionDiffers {
		t.Fatalf("got %v, want %s", err, CodeProjectionDiffers)
	}
}
