package gate

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const projectionKit = "../../../../packages/contract/conformance/projection/cases.json"

type projectionCase struct {
	Name       string            `json:"name"`
	Plans      []json.RawMessage `json:"plans"`
	Entries    json.RawMessage   `json:"entries"`
	Tools      json.RawMessage   `json:"tools"`
	Projection struct {
		Agents json.RawMessage `json:"agents"`
	} `json:"projection"`
}

func readProjectionKit(t *testing.T) []projectionCase {
	t.Helper()
	raw, err := os.ReadFile(projectionKit)
	if err != nil {
		t.Fatalf("reading the projection kit: %v", err)
	}
	var kit struct {
		Cases []projectionCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	return kit.Cases
}

func layoutOf(t *testing.T, c projectionCase) chain.Layout {
	t.Helper()
	files := map[string][]byte{entriesFile: c.Entries, toolsFile: c.Tools}
	for _, plan := range c.Plans {
		var named struct {
			Agent string `json:"agent"`
		}
		if err := json.Unmarshal(plan, &named); err != nil {
			t.Fatal(err)
		}
		files[plansFolder+named.Agent+".json"] = plan
	}
	return chain.Layout{Files: files}
}

// @obligation AC-30
// TestProjectionKit proves the Go connector derives the projection of every case of the projection kit exactly as the
// TypeScript release wrote it, so the two never disagree.
func TestProjectionKit(t *testing.T) {
	cases := readProjectionKit(t)
	if len(cases) < 2 {
		t.Fatalf("got %d kit cases, want at least 2", len(cases))
	}
	for _, c := range cases {
		agents, err := Derive(layoutOf(t, c))
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		if !sameJSON(agents, c.Projection.Agents) {
			got, _ := json.Marshal(agents)
			t.Fatalf("%s: got %s, want %s", c.Name, got, c.Projection.Agents)
		}
	}
}

// @obligation AC-30
// TestProjectionOfAnImageThatDiffers proves the gate refuses with release-projection-differs an image whose layout
// changes an agent, lacks entries.json or tools.json, or holds a plan that is not JSON, and that it reads the image
// it runs: the target image for an image target. An image that cannot be read now is tried again with no code.
func TestProjectionOfAnImageThatDiffers(t *testing.T) {
	c := readProjectionKit(t)[0]
	want, err := json.Marshal(map[string]json.RawMessage{"agents": c.Projection.Agents})
	if err != nil {
		t.Fatal(err)
	}
	changed := layoutOf(t, c)
	changed.Files[plansFolder+"refund.json"] = []byte(`{"agent":"refund","steps":[]}`)
	broken := layoutOf(t, c)
	broken.Files[plansFolder+"refund.json"] = []byte(`{"agent":`)
	twice := layoutOf(t, c)
	twice.Files[plansFolder+"refund.json"] = []byte(`{} {}`)
	noTools := layoutOf(t, c)
	delete(noTools.Files, toolsFile)
	cases := map[string]struct {
		layout chain.Layout
		want   string
	}{
		"the kit layout":    {layoutOf(t, c), admitted},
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
	w := newWorld(t, staging, nil)
	w.layout.err = errors.New("the engine is restarting")
	if err := w.admit(w.release(rel{}), imageA, nil, w.ring.a); err == nil || codeOf(err) != "" {
		t.Fatalf("got %v, want an error with no code", err)
	}
	w.gate.opts.Layout = nil
	wantCode(t, "no layout reader", w.admit(w.release(rel{}), imageA, nil, w.ring.a), CodeProjectionDiffers)
}

// TestDeriveReadsLikeJavaScript proves the derivation follows the kit rules where JavaScript decides: an approval's
// within that does not read gives null, a missing count and approval name are left out, via keys set to false are
// not channels, a missing job leaves its text out and money rounds half up.
func TestDeriveReadsLikeJavaScript(t *testing.T) {
	plan := `{"agent":"a","manifest":{},"connections":["x:read"],"budget":{"run":{"money":{"amount":0.125,` +
		`"currency":"EUR"}}},"steps":[{"id":"s","kind":"approval","approvers":["lead"],"via":{"slack":false,` +
		`"email":true},"within":"soon"},{"id":"t","kind":"tool","tool":"y","connection":"x","dataClasses":["secret"]}]}`
	agents, err := Derive(chain.Layout{Files: map[string][]byte{
		entriesFile: []byte(`{}`), toolsFile: []byte(`{}`), "plans/a.json": []byte(plan), "README.md": []byte("x"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"approvals":[{"channel":"email","who":"lead","within_s":null}],"budget":{"per_run":{"amount_minor":13,` +
		`"currency":"EUR"}},"connections":[{"keys":[],"name":"x"}],"data_classes":["secret"],"hosts":[],` +
		`"job":{"by":"person"},"module":null,"name":"a","never":[],"steps":2,"tools":[{"name":"x/y"}]}]`
	if !sameJSON(agents, json.RawMessage(want)) {
		got, _ := json.Marshal(agents)
		t.Fatalf("got %s, want %s", got, want)
	}
	brokenEntries := chain.Layout{Files: map[string][]byte{entriesFile: []byte(`{`), toolsFile: []byte(`{}`)}}
	if _, err := Derive(brokenEntries); err == nil {
		t.Fatal("a broken entries.json derived a projection")
	}
	if jsString(1.5) != "[object Object]" || jsString(true) != "true" || sameJSON(func() {}, nil) {
		t.Fatal("jsString or sameJSON read a value unlike JavaScript")
	}
	if _, err := readOrdered([]byte(`{"a":[1,}`)); err == nil {
		t.Fatal("a broken list was read")
	}
	if err := (&Gate{}).projected(context.Background(), "", nil); codeOf(err) != CodeProjectionDiffers {
		t.Fatalf("got %v, want %s", err, CodeProjectionDiffers)
	}
}
