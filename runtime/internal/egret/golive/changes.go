package golive

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// diffView is the "See changes" part of the page: every changed file with its counts, the shown lines marked + and -
// and, when lines were cut, how many more exist.
type diffView struct {
	None        bool
	Unavailable bool
	Files       []seams.DiffFile
	Lines       []lineView
	Shown       string
	Total       string
	More        string
	Cut         bool
}

// lineView is one shown diff line: its mark, its file and its text, all escaped by the template.
type lineView struct {
	Mark, File, Text string
}

// The diff template. The lines are text in a pre element, never HTML: html/template escapes every character the AI
// wrote. Each line starts with + or - and the legend says it in words, so nothing is told by colour alone.
const diffTemplate = `<section aria-labelledby="changes"><h2 id="changes">Changes by the AI</h2>` +
	`{{if .None}}<p class="restates">There are no changes by the AI to show for this release.</p>` +
	`{{else if .Unavailable}}<p class="restates">The diff is not available on this server for this release. ` +
	`The full diff is on your laptop.</p>{{else}}` +
	`<table><caption>Changed files</caption><thead><tr><th scope="col">File</th>` +
	`<th scope="col">Lines added</th><th scope="col">Lines removed</th></tr></thead><tbody>` +
	`{{range .Files}}<tr><td><code>{{.Path}}</code></td><td>{{.Added}}</td><td>{{.Removed}}</td></tr>{{end}}` +
	`</tbody></table>` +
	`<p class="restates">Lines starting with + were added. Lines starting with - were removed.</p>` +
	`<pre class="diff" tabindex="0" aria-label="Changed lines">{{range .Lines}}{{.Mark}} {{.File}}: {{.Text}}` +
	"\n" + `{{end}}</pre>` +
	`{{if .Cut}}<p class="restates" data-diff-cut>Showing the first {{.Shown}} of {{.Total}} changed lines. ` +
	`{{.More}} more are not shown here. The full diff is on your laptop.</p>{{end}}` +
	`{{end}}</section>`

// changes shows the Go live page with the changes by the AI after a passkey check of purpose show bound to the
// release digest.
func (h handler) changes(w http.ResponseWriter, r *http.Request) {
	route := chain.GoLiveRoute()
	if h.opts.Diffs == nil {
		passkey.Refused(w, route, chain.Refuse(chain.CodeGoLiveNotWaiting))
		return
	}
	if _, _, _, err := h.checked(r, seams.PurposeShow); err != nil {
		passkey.Refused(w, route, err)
		return
	}
	diff, err := h.opts.Diffs.AIDiff(r.Context(), h.opts.MarkEnvironment, MaxLines)
	if errors.Is(err, seams.ErrNotFound) {
		h.show(w, r, &diffView{None: true})
		return
	}
	if err != nil {
		slog.Warn("the AI diff of a release is not available", "release", r.PathValue("release_digest"),
			"error", err)
		h.show(w, r, &diffView{Unavailable: true})
		return
	}
	h.show(w, r, viewOf(diff))
}

func viewOf(diff seams.Diff) *diffView {
	out := &diffView{
		Files: diff.Files, Cut: diff.Cut, Shown: grouped(len(diff.Lines)), Total: grouped(diff.TotalLines),
		More: grouped(diff.TotalLines - len(diff.Lines)),
	}
	for _, line := range diff.Lines {
		out.Lines = append(out.Lines, lineView{Mark: string(line.Op), File: line.File, Text: line.Text})
	}
	return out
}

// grouped writes a count with a comma every three digits: 2,000.
func grouped(n int) string {
	text := strconv.Itoa(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}
