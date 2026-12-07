package pages

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// drawn is what the view script drew in the stand-in DOM.
type drawn struct {
	Status string `json:"status"`
	Answer node   `json:"answer"`
	Hidden bool   `json:"hidden"`
	Posts  []struct {
		Message map[string]any `json:"message"`
		Target  string         `json:"target"`
	} `json:"posts"`
}

// node is one element the script drew.
type node struct {
	Tag      string `json:"tag"`
	Text     string `json:"text"`
	Class    string `json:"class"`
	Role     string `json:"role"`
	Column   string `json:"column"`
	Scope    string `json:"scope"`
	Children []node `json:"children"`
}

// flat lists the node and every node below it, in order.
func (n node) flat() []node {
	out := []node{n}
	for _, child := range n.Children {
		out = append(out, child.flat()...)
	}
	return out
}

// texts are the text of every node with the tag.
func (n node) texts(tag string) []string {
	var out []string
	for _, one := range n.flat() {
		if one.Tag == tag {
			out = append(out, one.Text)
		}
	}
	return out
}

// drawAnswer runs the view script with node in a stand-in DOM, for a page kind and the answer the server sent.
func drawAnswer(t *testing.T, kind, answer string) drawn {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is not installed; the page script tests run with node")
	}
	harness := filepath.Join(t.TempDir(), "compare-dom.mjs")
	if err := os.WriteFile(harness, []byte(compareHarness), 0o600); err != nil {
		t.Fatalf("writing the harness: %v", err)
	}
	script := filepath.Join("static", CompareScript)
	command := exec.CommandContext(t.Context(), node, harness, script, kind, answer) //nolint:gosec // fixed files
	out, err := command.Output()
	if err != nil {
		t.Fatalf("running the view script: %v %s", err, out)
	}
	var run drawn
	if err := json.Unmarshal(out, &run); err != nil {
		t.Fatalf("reading %s: %v", out, err)
	}
	return run
}

// differsAnswer is a comparison answer with one changed setting and one added setting that is still marked waiting.
func differsAnswer() string {
	row := `{"agent":"support","name":"budget.run.money","label":"Budget per run","change":"changed",` +
		`"change_word":"Changed","base":"USD 2.00","next":"USD 5.00"}`
	waiting := `{"agent":"support","name":"budget.park.wait","label":"Parked run waits","change":"added",` +
		`"change_word":"Added","base":"Not in this release","next":"2h","waiting":true}`
	return `{"purpose":"compare","environment":"staging","state":"differs",` +
		`"columns":[{"title":"Production (release 3)"},{"title":"staging (release 4)"}],"flows":[],` +
		`"settings":[` + row + `,` + waiting + `],` +
		`"words":{"item":"What","change":"Change","flows":"Flows","settings":"Settings"}}`
}

// roles counts the tables, column headers and named cells a drawing holds.
func (n node) roles() (tables, headers, cells int) {
	for _, one := range n.flat() {
		switch {
		case one.Tag == "table" && one.Role == "table":
			tables++
		case one.Tag == "th" && one.Role == "columnheader" && one.Scope == "col":
			headers++
		case one.Tag == "td" && one.Role == "cell" && one.Column != "":
			cells++
		}
	}
	return tables, headers, cells
}

// @obligation AC-54
// TestAC54TheComparisonIsARealTableWithItsColumnHeaders proves, in a stand-in DOM, that a differing answer draws one
// real table with column headers whose cells name their column.
func TestAC54TheComparisonIsARealTableWithItsColumnHeaders(t *testing.T) {
	run := drawAnswer(t, "compare", differsAnswer())
	got := strings.Join(run.Answer.texts("th"), "|")
	if got != "What|Change|Production (release 3)|staging (release 4)" {
		t.Fatalf("got headers %s, want a real table with its column headers", got)
	}
	if tables, headers, cells := run.Answer.roles(); tables != 1 || headers != 4 || cells != 8 {
		t.Fatalf("got %d tables, %d headers and %d named cells, want 1, 4 and 8", tables, headers, cells)
	}
}

// @obligation AC-53
// TestAC53EgretIsToldShownAndNothingOfTheAnswer proves, in a stand-in DOM, that after an answer is drawn the last
// message to Egret is "shown" at the pinned origin and holds nothing of the answer.
func TestAC53EgretIsToldShownAndNothingOfTheAnswer(t *testing.T) {
	run := drawAnswer(t, "compare", differsAnswer())
	last := run.Posts[len(run.Posts)-1]
	raw, _ := json.Marshal(last.Message)
	if run.Hidden || last.Target != origin || string(raw) != `{"result":"shown","type":"baori-view-done"}` {
		t.Fatalf("got %v to %s, want shown and nothing of the answer", string(raw), last.Target)
	}
}

// labelRow is the cell of a drawing whose first child is the label, and false when none is.
func (n node) labelRow(label string) (node, bool) {
	for _, one := range n.flat() {
		if one.Tag == "td" && len(one.Children) >= 2 && one.Children[0].Text == label {
			return one, true
		}
	}
	return node{}, false
}

// @obligation AC-54
// TestAC54ARowShowsItsPlainLabelFirstAndItsExactNameBelow proves, in a stand-in DOM, that the plain label comes first
// and the exact name sits in the small element below it.
func TestAC54ARowShowsItsPlainLabelFirstAndItsExactNameBelow(t *testing.T) {
	cell, found := drawAnswer(t, "compare", differsAnswer()).Answer.labelRow("Budget per run")
	if !found || cell.Children[1].Text != "support · budget.run.money" || cell.Children[1].Class != "name" {
		t.Fatalf("got %+v, want the label first and the exact name in the small element below", cell)
	}
}

// @obligation AC-54
// TestAC54TheChangeIsSaidInWordsAndAWaitingSettingCarriesItsSentence proves, in a stand-in DOM, that each row says its
// change in a word cell with both values, and a setting still marked waiting carries its fixed sentence.
func TestAC54TheChangeIsSaidInWordsAndAWaitingSettingCarriesItsSentence(t *testing.T) {
	tree := drawAnswer(t, "compare", differsAnswer()).Answer
	words := strings.Join(tree.texts("td"), "|")
	for _, want := range []string{"Changed", "Added", "USD 5.00", "USD 2.00"} {
		if !strings.Contains(words, want) {
			t.Fatalf("got cells %s, want %s", words, want)
		}
	}
	if got := strings.Join(tree.texts("span"), "|"); !strings.Contains(got, "WAITING") ||
		!strings.Contains(got, "Parked run waits") {
		t.Fatalf("got %s, want the waiting setting's sentence beside its label", got)
	}
}

// @obligation AC-54
// TestAC54EveryEmptyStateIsOneFixedSentence proves, in a stand-in DOM, that the same state, nothing live in production
// and no second release each draw their one fixed sentence alone, and so does a samples page with no samples.
func TestAC54EveryEmptyStateIsOneFixedSentence(t *testing.T) {
	for state, want := range map[string]string{"same": "SAME", "no-production": "NOPROD", "no-other": "NOOTHER"} {
		got := drawAnswer(t, "compare", `{"state":"`+state+`","flows":[],"settings":[],"words":{}}`).Answer
		if len(got.Children) != 1 || got.Children[0].Text != want {
			t.Fatalf("got %+v for %s, want the fixed sentence %s alone", got, state, want)
		}
	}
	none := drawAnswer(t, "samples", `{"state":"none","samples":[],"words":{}}`).Answer
	if len(none.Children) != 1 || none.Children[0].Text != "NOSAMPLES" {
		t.Fatalf("got %+v, want the no-samples sentence", none)
	}
}

// @obligation AC-52
// TestAC52TheSamplesAreDrawnAsPlainTextInsideThePage proves, in a stand-in DOM, that a sample's markup is written as
// text, never as HTML, with its agent and run as the heading.
func TestAC52TheSamplesAreDrawnAsPlainTextInsideThePage(t *testing.T) {
	samples := `{"state":"ready","words":{"input":"Input","before":"Answer on record","after":"Answer in shadow"},` +
		`"samples":[{"agent":"support","run":"r1","at":"2026-12-07T10:00:00Z",` +
		`"input":"{\"q\":\"<b>hi</b>\"}","after":"ok"}]}`
	got := drawAnswer(t, "samples", samples).Answer
	if pre := got.texts("pre"); len(pre) != 2 || pre[0] != `{"q":"<b>hi</b>"}` || got.texts("h2")[0] != "support · r1" {
		t.Fatalf("got %+v, want the sample drawn as plain text", got)
	}
}
