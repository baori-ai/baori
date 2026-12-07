package pages

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

const origin = "https://egret.example"

// compareHarness is the stand-in DOM that runs the view script.
const compareHarness = `// A stand-in DOM that runs the view script with a kind and an answer, printing what it drew.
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
// TestAC54TheCompareScriptIsAStaticFileWithItsHashInThePageHeaderAndTheTag proves the view script is one embedded file,
// the
// page that names it carries its sha256 in the Content-Security-Policy and in the script tag's integrity, and the
// hash is that of the file's exact bytes, so a changed file with an old hash would not run.
func TestAC54TheCompareScriptIsAStaticFileWithItsHashInThePageHeaderAndTheTag(t *testing.T) {
	raw, ok := Script(CompareScript)
	if !ok || len(raw) == 0 {
		t.Fatal("want the view script under pages/static")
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
		!strings.Contains(body, `src="`+StaticPrefix+CompareScript+`"`) ||
		!strings.Contains(body, `integrity="`+strings.ReplaceAll(want, "+", "&#43;")+`"`) {
		t.Fatalf("got CSP %q and %s, want the hash of the view script in both", csp, body)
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
			t.Fatalf("got %q in the view script, want it banned", banned)
		}
	}
	for _, want := range []string{
		"peer.postMessage(message, origin)", "event.origin !== origin", "event.source !== peer",
		"result: 'shown'", "result: code", "[view.dataset.header]: link",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("got the view script without %q, want it", want)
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
