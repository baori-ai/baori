package pages

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const origin = "https://egret.example"

// compareHarness is the stand-in DOM that runs compare.js.
const compareHarness = `// A stand-in DOM that runs compare.js with a kind and an answer and prints the tree it drew.
import { readFileSync } from 'node:fs'
import vm from 'node:vm'

const [scriptPath, kind, answerJSON] = process.argv.slice(2)
const egret = 'https://egret.example'
class El {
  constructor(tag, data = {}) {
    Object.assign(this, { tag, dataset: { ...data }, attributes: {}, children: [], textContent: '', hidden: false,
      className: '', listeners: {} })
  }
  setAttribute(name, value) { this.attributes[name] = value }
  focus() {}
  append(...children) { this.children.push(...children) }
  replaceChildren() { this.children = [] }
  addEventListener(type, fn) { this.listeners[type] = fn }
  querySelector(s) { return this.found?.[s] ?? null }
  querySelectorAll(s) { return this.foundAll?.[s] ?? [] }
  tree() {
    return { tag: this.tag, text: this.textContent, class: this.className, role: this.attributes.role,
      column: this.dataset.column, scope: this.scope, children: this.children.map((c) => c.tree()) }
  }
}
const posts = []
const win = { addEventListener: (t, fn) => { win.on = { ...win.on, [t]: fn } } }
const egretWindow = { postMessage: (message, target) => posts.push({ message, target }) }
win.parent = egretWindow
win.opener = null
const b64url = (s) => Buffer.from(s).toString('base64url')
const nonce = Buffer.from(JSON.stringify({ nonce: 'n'.repeat(22) })).toString('base64')
const link = b64url(JSON.stringify({ payload: nonce }))
const status = new El('p'), button = new El('button'), ask = new El('p'), answer = new El('div')
ask.found = { button }
const view = new El('section', {
  egretOrigin: egret, challenge: '/c', viewPath: '/v', header: 'Baori-View-Link', kind })
view.found = { '[data-view-status]': status, '[data-view-ask]': ask, '[data-view-answer]': answer }
const sentences = { 'compare-same': 'SAME', 'compare-no-production': 'NOPROD', 'compare-no-other': 'NOOTHER',
  'compare-waiting': 'WAITING', 'samples-none': 'NOSAMPLES', failed: 'FAILED' }
view.foundAll = { '[data-view-sentences] li': Object.entries(sentences).map(([code, t]) => {
  const li = new El('li', { code }); li.textContent = t; return li }) }
const elements = { '[data-view]': view, h1: new El('h1') }
const fetch = async (path) => path === '/c'
  ? { ok: true, json: async () => ({ id: 'c1', challenge: b64url('x'), rp_id: 'r' }) }
  : { ok: true, json: async () => JSON.parse(answerJSON) }
const navigator = { credentials: { get: async () => ({ rawId: new Uint8Array([1]).buffer, response: {
  clientDataJSON: new Uint8Array([2]).buffer, authenticatorData: new Uint8Array([3]).buffer,
  signature: new Uint8Array([4]).buffer } }) } }
const document = { querySelector: (s) => elements[s] ?? null, createElement: (t) => new El(t) }
const context = vm.createContext({ document,
  window: win, navigator, fetch, TextDecoder, atob, btoa, Uint8Array, JSON, Map, setTimeout: () => 0 })
vm.runInContext(readFileSync(scriptPath, 'utf8'), context)
win.on.message({ origin: egret, source: egretWindow, data: { type: 'baori-view-link', link } })
button.listeners.click()
for (let i = 0; i < 10; i++) await new Promise((r) => setImmediate(r))
const drew = { status: status.textContent, answer: answer.tree(), hidden: answer.hidden, posts }
process.stdout.write(JSON.stringify(drew))
`

// @obligation AC-54
// TestAC54TheCompareScriptIsAStaticFileWithItsHashInThePageHeaderAndTheTag proves compare.js is one embedded file,
// the
// page that names it carries its sha256 in the Content-Security-Policy and in the script tag's integrity, and the
// hash is that of the file's exact bytes, so a changed file with an old hash would not run.
func TestAC54TheCompareScriptIsAStaticFileWithItsHashInThePageHeaderAndTheTag(t *testing.T) {
	raw, ok := Script(CompareScript)
	if !ok || len(raw) == 0 {
		t.Fatal("want compare.js under pages/static")
	}
	sum := sha256.Sum256(raw)
	want := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
	if got, _ := ScriptHash(CompareScript); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	rec := httptest.NewRecorder()
	Render(rec, http.StatusOK, Page{
		Title: "Compare", Body: template.HTML("<p>x</p>"), Script: CompareScript, FrameOrigin: origin, Full: true,
	})
	csp := rec.Header().Get("Content-Security-Policy")
	body := rec.Body.String()
	if !strings.Contains(csp, "script-src 'self' '"+want+"'") || !strings.Contains(csp, "frame-ancestors "+origin+";") ||
		strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") ||
		!strings.Contains(body, `src="`+StaticPrefix+`compare.js"`) ||
		!strings.Contains(body, `integrity="`+strings.ReplaceAll(want, "+", "&#43;")+`"`) {
		t.Fatalf("got CSP %q and %s, want the hash of compare.js in both", csp, body)
	}
}

// @obligation AC-53
// TestAC53TheCompareScriptAddsNoConfirmButtonAndWritesEveryAnswerAsText proves the script draws no button, writes no
// HTML, runs no string as code, opens no frame, answers Egret only at the pinned origin and never with a setting or
// a sample, and takes the link only by a message from Egret's own window.
func TestAC53TheCompareScriptAddsNoConfirmButtonAndWritesEveryAnswerAsText(t *testing.T) {
	raw, _ := Script(CompareScript)
	script := string(raw)
	for _, banned := range []string{
		"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function",
		"createElement('button')", "createElement('iframe')", "createElement('script')", "postMessage(message, '*')",
		"location.search", "location.href", "localStorage", "sessionStorage",
	} {
		if strings.Contains(script, banned) {
			t.Fatalf("got %q in compare.js, want it banned", banned)
		}
	}
	for _, want := range []string{
		"peer.postMessage(message, origin)", "event.origin !== origin", "event.source !== peer",
		"result: 'shown'", "result: code", "[view.dataset.header]: link",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("got compare.js without %q, want it", want)
		}
	}
	messages := regexp.MustCompile(`tell\(\{[^}]*\}\)`).FindAllString(script, -1)
	if len(messages) != 4 {
		t.Fatalf("got %d messages to Egret, want 4 (ready, received, shown, refused)", len(messages))
	}
	for _, message := range messages {
		if !regexp.MustCompile(`^tell\(\{ type: '[a-z-]+'(, result: ('shown'|code))? \}\)$`).MatchString(message) {
			t.Fatalf("got %s, want a type and a code alone", message)
		}
	}
}

// @obligation AC-54
// TestAC54TheStylesheetStacksTheTableAtNarrowWidthAndNeverTellsAChangeByColourAlone proves the compare stylesheet is
// served as CSS with no-store, loads nothing from elsewhere, stacks rows below 40rem with each value named by its
// column, keeps the column headers readable to a screen reader, and draws each change as a word cell and an edge.
func TestAC54TheStylesheetStacksTheTableAtNarrowWidthAndNeverTellsAChangeByColourAlone(t *testing.T) {
	rec := httptest.NewRecorder()
	Assets(nil).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, CompareStylePath, nil))
	css := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "no-") ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("got %d %v, want CSS served no-store", rec.Code, rec.Header())
	}
	for _, banned := range []string{"@import", "url(", "expression("} {
		if strings.Contains(css, banned) {
			t.Fatalf("got %q in the stylesheet, want nothing loaded from elsewhere", banned)
		}
	}
	checkStacked(t, css)
}

// checkStacked fails unless the stylesheet stacks the rows below 40rem, names each value by its column and draws each
// change by a word and an edge.
func checkStacked(t *testing.T, css string) {
	t.Helper()
	media := regexp.MustCompile(`@media \(max-width: 40rem\) \{[\s\S]*\}`).FindString(css)
	for _, want := range []string{"display: block", "content: attr(data-column)", "clip: rect(0 0 0 0)"} {
		if !strings.Contains(media, want) {
			t.Fatalf("got no %q below 40rem, want rows stacked with their column names", want)
		}
	}
	if strings.Contains(media, "display: none") || strings.Contains(media, "visibility: hidden") {
		t.Fatal("want the column headers hidden visually only, never from a screen reader")
	}
	for _, want := range []string{".change-added", ".change-changed", ".change-removed", ".word", ".name"} {
		if !strings.Contains(css, want) {
			t.Fatalf("got no %s rule, want each change drawn by a word and an edge", want)
		}
	}
	if strings.Contains(css, "overflow-x: scroll") || strings.Contains(css, "white-space: nowrap") {
		t.Fatal("want nothing that scrolls sideways at 320 CSS px")
	}
}

// drawn is what compare.js drew in the stand-in DOM.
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

// drawAnswer runs compare.js with node in a stand-in DOM, for a page kind and the answer the server sent.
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
		t.Fatalf("running compare.js: %v %s", err, out)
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
