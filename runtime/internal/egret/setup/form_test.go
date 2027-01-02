package setup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// @obligation AC-16
// TestAC16TheFormIsOnePlainFormAndTheCopyIsPinned proves the form is one plain HTML POST with no script, one labelled
// password input that is never given a value, and one submit button, and pins each state's sentence with its role.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC16TheFormIsOnePlainFormAndTheCopyIsPinned(t *testing.T) {
	r := newRig(t)
	form := r.get().body
	input := regexp.MustCompile(`<input [^>]*>`).FindAllString(form, -1)
	if len(input) != 1 || strings.Count(form, "<form") != 1 || strings.Count(form, "<button") != 1 ||
		strings.Contains(form, "<script") || !strings.Contains(form, `method="post"`) {
		t.Fatalf("the form is not one plain post with one input and one button: %s", form)
	}
	for _, attribute := range []string{
		`id="setup-key"`, `type="password"`, `autocomplete="off"`, `spellcheck="false"`, "autofocus",
	} {
		if !strings.Contains(input[0], attribute) {
			t.Fatalf("the input lacks %s: %s", attribute, input[0])
		}
	}
	if !strings.Contains(form, `<label class="field-label" for="setup-key">Enrolment key</label>`) ||
		!strings.Contains(form, `<button class="submit" type="submit">`) || strings.Contains(input[0], "value") {
		t.Fatalf("the input has no visible label, the button is not a submit, or the input has a value: %s", form)
	}
	pinned := map[string][2]string{
		CodeMismatch: {
			roleAlert, "This is not the key for this server. Paste the enrolment key Egret showed you when you started the " +
				"set-up.",
		},
		CodeMalformed:   {roleAlert, "The key is 64 letters and digits. Paste the whole key again."},
		CodeRateLimited: {roleAlert, "Too many tries. Wait a minute, then try again."},
	}
	posts := map[string]string{CodeMismatch: otherKey, CodeMalformed: "short"}
	for code, value := range posts {
		got := r.post("192.0.2.1:1", value)
		expectCopy(t, got.body, code, pinned[code])
		if strings.Contains(got.body, "value=") || !strings.Contains(got.body, `<form class="setup"`) {
			t.Fatalf("after %s the form is gone or the input has a value", code)
		}
	}
	for range PerCaller {
		r.post("192.0.2.2:1", "short")
	}
	expectCopy(t, r.post("192.0.2.2:1", "short").body, CodeRateLimited, pinned[CodeRateLimited])
	accepted := r.post("192.0.2.3:1", theKey).body
	expectCopy(t, accepted, CodeAccepted, [2]string{roleStatus, "The key is held and the connector is enrolling " +
		"now. You can close this window. See the result of enrolment on the Egret dashboard or in the connector log."})
	expectCopy(t, r.post("192.0.2.4:1", theKey).body, CodeClosed, [2]string{roleStatus, "This server already has its " +
		"key or is enrolled. Nothing more to do here. This server holds its key and is enrolling now. See the result " +
		"of enrolment on the Egret dashboard or in the connector log."})
	if strings.Contains(accepted, "<form") {
		t.Fatalf("the accepted page still shows the form")
	}
}

// expectCopy checks a page carries the code with its role and its exact sentence.
func expectCopy(t *testing.T, body, code string, pinned [2]string) {
	t.Helper()
	role, sentence := pinned[0], pinned[1]
	shown := regexp.MustCompile(`role="` + role + `"[^>]*data-code="` + code + `">([^<]*)<`).FindStringSubmatch(body)
	if shown == nil || strings.ReplaceAll(shown[1], "&#39;", "'") != sentence {
		t.Fatalf("%s is not shown with role %s and its sentence: %s", code, role, body)
	}
}

// @obligation AC-16
// TestAC16TheShellStylesTheFieldAndTheButtonAt320px proves the shell stylesheet gives the set-up page's field and
// submit button token colours, a full width that fits a 320px screen, a 44px touch height and visible keyboard focus.
func TestAC16TheShellStylesTheFieldAndTheButtonAt320px(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "pages", "page.css"))
	if err != nil {
		t.Fatalf("reading the shell stylesheet: %v", err)
	}
	css := string(raw)
	rule := func(selector string) string {
		_, after, _ := strings.Cut(css, "\n"+selector+" {")
		block, _, _ := strings.Cut(after, "}")
		return block
	}
	const touchHeight = "min-height: calc(var(--space-7) - var(--space-1))"
	for selector, wants := range map[string][]string{
		".field": {
			"width: 100%", "min-width: 0", touchHeight, "solid var(--color-control)", "var(--color-text)",
			"var(--color-surface)",
		},
		".submit":      {"width: 100%", touchHeight, "var(--color-accent)", "var(--color-on-accent)"},
		".field-label": {"display: block"},
	} {
		block := rule(selector)
		for _, want := range wants {
			if !strings.Contains(block, want) {
				t.Fatalf("%s lacks %q: %s", selector, want, block)
			}
		}
	}
	if !strings.Contains(css, ".field:focus-visible,\n.submit:focus-visible {\n  outline: var(--focus-width") {
		t.Fatalf("the field and the button show no keyboard focus")
	}
	if !strings.Contains(newRig(t).get().body, `class="page page-full"`) {
		t.Fatalf("the set-up page is not in the full layout")
	}
}
