package signin

import (
	_ "embed"
	"html/template"
	"net/http"
)

//go:embed page.html
var pageText string

// page is what one guard-served sign-in page shows. Every value is the guard's own words or a declared name, never a
// value the vendor sent back.
type page struct {
	Title      string
	Lines      []string
	Scopes     []string
	Missing    []string
	Connection string
	Link       string
	Picker     string
}

// headers keep a sign-in page out of every cache and frame, and let it reach nothing but its own form and the vendor.
func headers(w http.ResponseWriter, formTo string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'"+
		formTo+"; frame-ancestors 'none'; base-uri 'none'")
}

func render(w http.ResponseWriter, status int, shown page, formTo string) {
	headers(w, formTo)
	w.WriteHeader(status)
	_ = template.Must(template.New("page").Parse(pageText)).Execute(w, shown)
}

// outcomePage names each redirect outcome in plain words, with a way to start again.
func outcomePage(outcome Outcome) page {
	again := "Ask for a new sign-in link to start again: run baori connect " + outcome.Connection +
		", or try the call again for a new link."
	shown := page{Title: "Sign-in did not complete", Connection: outcome.Connection}
	switch outcome.Kind {
	case outcomeSignedIn:
		return page{Title: "Signed in", Picker: outcome.Picker, Lines: []string{"You are signed in to " +
			outcome.Connection + ". You may close this tab."}}
	case outcomeAlready:
		return page{Title: "Signed in", Lines: []string{"This sign-in to " + outcome.Connection +
			" is already done. You may close this tab."}}
	case outcomeCancelled:
		shown.Lines = []string{"The sign-in was cancelled at the tool, so nothing changed.", again}
	case outcomeMissing:
		shown.Lines = []string{"Approve every permission the sign-in asks for, so the agent can do its work.", again}
		shown.Missing = outcome.Missing
	case outcomeUnreachable:
		shown.Lines = []string{"The tool did not answer in time, so nothing changed.", again}
	case outcomeExpired:
		shown.Lines = []string{
			"This sign-in link has expired or was already used, so nothing changed.",
			"Ask for a new sign-in link to start again.",
		}
	default:
		shown.Lines = []string{"The tool refused the sign-in, so nothing changed.", again}
	}
	return shown
}
