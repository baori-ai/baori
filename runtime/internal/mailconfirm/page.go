package mailconfirm

import (
	_ "embed"
	"html/template"
	"io"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// The states the confirm page shows.
const (
	StateConfirm  = "confirm"
	StateAnswered = "answered"
	StateExpired  = "expired"
	StateUsed     = "used"
	StateWrong    = "wrong"
	StatePasskey  = "passkey"
	StateSuccess  = "success"
)

// The fixed sentences of the states that name nothing of the approval.
const (
	ExpiredText = "This approval has expired. Nothing was approved."
	UsedText    = "This link has already been used. Open the approval in the console to see its answer."
	WrongText   = "This link was sent to someone else. Sign in as the person it was sent to."
	PasskeyText = "This approval needs a fresh confirmation. Open this page in Safari or your browser to confirm " +
		"with your passkey."
	NotALink = "This is not an approval link of this runtime."
)

// The form values of the two buttons, and the decisions they record.
const (
	ValueApprove = "approve"
	ValueReject  = "reject"
)

// StylePath and TokensPath are where the page's own layout and the @baori/tokens stylesheet are served.
const (
	StylePath  = Prefix + "style/page.css"
	TokensPath = Prefix + "style/tokens.css"
)

//go:embed page.css
var pageCSS []byte

//go:embed page.html
var pageHTML string

// View is one rendering of the page: its state, its sentence, and for the confirm and passkey states the form.
type View struct {
	State     string
	Text      string
	Title     string
	Action    string
	Decision  string
	Challenge string
	PromptURL string
	Restates  string
}

// ConfirmText is the heading of the confirm state.
func ConfirmText(title string) string {
	return "Approve or reject: " + title
}

// AnsweredText is the sentence of an approval already answered, from its last answer.
func AnsweredText(approval store.Approval) string {
	name, at, word := "someone", time.Time{}, "Rejected"
	if len(approval.Answers) > 0 {
		last := approval.Answers[len(approval.Answers)-1]
		name, at = last.By, last.At
		if last.Decision == store.ApprovalApproved {
			word = "Approved"
		}
	}
	if approval.Status == store.ApprovalApproved {
		word = "Approved"
	}
	return "Already answered by " + name + " on " + When(at) + ". Answer: " + word + "."
}

// When writes a moment as the page shows it, in UTC.
func When(at time.Time) string {
	return at.UTC().Format("2 January 2006 at 15:04 UTC")
}

// SuccessText is the sentence of an answer recorded.
func SuccessText(decision, title, runID string) string {
	word := "rejected"
	if decision == store.ApprovalApproved {
		word = "approved"
	}
	return "Done. You " + word + " " + title + " for run " + runID + "."
}

// decisionOf reads a button's value as the decision it records, and false for anything else.
func decisionOf(value string) (string, bool) {
	switch value {
	case ValueApprove:
		return store.ApprovalApproved, true
	case ValueReject:
		return store.ApprovalDeclined, true
	default:
		return "", false
	}
}

func statusOf(state string) int {
	switch state {
	case StateExpired, StateUsed:
		return http.StatusGone
	case StateWrong:
		return http.StatusForbidden
	case StateChanged:
		return http.StatusConflict
	default:
		return http.StatusOK
	}
}

// pageTemplate parses the page once per handler.
func pageTemplate() *template.Template {
	return template.Must(template.New("page").Parse(pageHTML))
}

// headers are the page's: never cached, never framed, never indexed, no referrer that would carry the token on, and
// a policy that allows no script at all.
func headers(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; "+
		"form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
}

// render writes one view with its status. A HEAD gets the headers alone.
func render(w http.ResponseWriter, r *http.Request, page *template.Template, view View) {
	headers(w)
	w.WriteHeader(statusOf(view.State))
	if r.Method == http.MethodHead {
		return
	}
	_ = page.Execute(w, view)
}

func serveCSS(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

// readAll reads a stylesheet, or nothing when it cannot be read.
func readAll(file io.Reader) []byte {
	body, _ := io.ReadAll(file)
	return body
}
