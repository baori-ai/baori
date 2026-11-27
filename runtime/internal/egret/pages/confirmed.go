package pages

import (
	"html/template"
	"net/http"
	"strings"
)

// DoneSentence is what a confirmation window says once the answer is confirmed and the browser kept it open.
const DoneSentence = "Done. You can close this window."

// DoneScript is the page script that closes a confirmation window a script opened.
const DoneScript = "done.js"

// confirmedTemplate is the body of a confirmed page: what changed, then the done sentence as the status.
func confirmedTemplate() *template.Template {
	return template.Must(template.New("confirmed").Parse(
		`<p class="restates">{{.}}</p><p class="restates" role="status" data-done>` + DoneSentence + `</p>`))
}

// Confirmed writes the page a Go live or widening confirmation ends on: the sentence of what changed and the done
// sentence, with the script that closes the window when a script opened it. It refuses framing like every page.
func Confirmed(w http.ResponseWriter, title, sentence string) {
	var body strings.Builder
	_ = confirmedTemplate().Execute(&body, sentence)
	Render(w, http.StatusOK, Page{
		Title: title, Body: template.HTML(body.String()), //nolint:gosec // rendered by html/template, escaped
		Script: DoneScript,
	})
}
