package mailconfirm

import (
	"context"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Prefix is where the confirm pages are mounted: Server.Mount(Prefix, handler).
const Prefix = "/approve/"

// Via is the channel an answer from the confirm page is recorded under.
const Via = "email"

// stateInvalid is the view of a token that is not a link of this runtime.
const stateInvalid = "invalid"

// formLimit bounds a confirm form's body.
const formLimit = 4 << 10

// Clock is the time links and approvals are judged by.
type Clock interface {
	Now() time.Time
}

// Approvals reads one approval as the store holds it now.
type Approvals interface {
	Approval(id string) (store.Approval, error)
}

// Answerer is the engine's one answer path for a verified identity.
type Answerer interface {
	AnswerVerified(approvalID string, verified answering.Verified) (store.Approval, error)
}

// Challenger is the step-up gate a high-risk answer goes through: *stepup.Gate.
type Challenger interface {
	Challenge(ctx context.Context, person string, a stepup.Action) (stepup.Challenge, error)
	Redeem(ctx context.Context, challengeID, confirmation string, a stepup.Action) error
}

// Options wires a confirm page.
type Options struct {
	Links     *Links
	Spent     Spent
	Approvals Approvals
	Answers   Answerer
	// People finds the roles of the approver a link names. Nil names the approver alone.
	People answering.Directory
	// Gate gives a high-risk approval its fresh confirmation. Nil leaves a high-risk link on the passkey sentence.
	Gate  Challenger
	Clock Clock
	// Session names the person a console session in the request is signed in as, when there is one.
	Session func(*http.Request) (string, bool)
	// Tokens holds tokens.css of @baori/tokens. Nil serves no token stylesheet and the page falls back to its own.
	Tokens fs.FS
}

// Handler serves the confirm pages.
type Handler struct {
	options Options
	page    *template.Template
	mux     *http.ServeMux
}

// New returns the confirm pages' handler.
func New(options Options) *Handler {
	h := &Handler{options: options, page: pageTemplate(), mux: http.NewServeMux()}
	h.mux.HandleFunc("GET "+StylePath, func(w http.ResponseWriter, _ *http.Request) { serveCSS(w, pageCSS) })
	h.mux.HandleFunc("GET "+TokensPath, h.tokens)
	h.mux.HandleFunc("GET "+Prefix+"{token}", h.show)
	h.mux.HandleFunc("POST "+Prefix+"{token}", h.answer)
	h.mux.HandleFunc("POST "+Prefix+"{token}/redeem", h.redeem)
	return h
}

// ServeHTTP serves one request.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

// IsForm says a request is a confirm page's own form post, which carries no JSON.
func IsForm(r *http.Request) bool {
	return r.Method == http.MethodPost && len(r.URL.Path) > len(Prefix) && r.URL.Path[:len(Prefix)] == Prefix
}

func (h *Handler) tokens(w http.ResponseWriter, _ *http.Request) {
	if h.options.Tokens == nil {
		http.NotFound(w, nil)
		return
	}
	file, err := h.options.Tokens.Open("tokens.css")
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	defer func() { _ = file.Close() }()
	serveCSS(w, readAll(file))
}

// opened is one request's link and its approval, or the view already decided.
type opened struct {
	token    string
	link     Link
	approval store.Approval
}

// open reads the token and the approval, and gives the view of a link that cannot be answered, if it is one.
func (h *Handler) open(r *http.Request) (opened, *View) {
	token := r.PathValue("token")
	link, err := h.options.Links.Open(token)
	if err != nil {
		return opened{}, &View{State: stateInvalid, Text: NotALink}
	}
	approval, err := h.options.Approvals.Approval(link.Approval)
	if err != nil {
		return opened{}, &View{State: stateInvalid, Text: NotALink}
	}
	got := opened{token: token, link: link, approval: approval}
	return got, h.closed(r, got)
}

// closed is the view of a link that cannot be answered now: already answered, used, expired or for someone else.
func (h *Handler) closed(r *http.Request, got opened) *View {
	now := h.options.Clock.Now()
	switch {
	case got.approval.Status == store.ApprovalApproved || got.approval.Status == store.ApprovalDeclined:
		return &View{State: StateAnswered, Text: AnsweredText(got.approval)}
	case h.used(r.Context(), got.link.ID):
		return &View{State: StateUsed, Text: UsedText}
	case got.approval.Status == store.ApprovalExpired || !now.Before(got.link.Expires) ||
		answering.Due(got.approval, now):
		return &View{State: StateExpired, Text: ExpiredText}
	case h.someoneElse(r, got.link):
		return &View{State: StateWrong, Text: WrongText}
	}
	return nil
}

func (h *Handler) used(ctx context.Context, linkID string) bool {
	used, err := h.options.Spent.Used(ctx, linkID)
	return used || err != nil
}

func (h *Handler) someoneElse(r *http.Request, link Link) bool {
	if h.options.Session == nil {
		return false
	}
	person, found := h.options.Session(r)
	return found && person != link.Addressee() && person != link.To
}

// show answers GET and HEAD: it only ever shows the page, so a scanner or a preview records nothing.
func (h *Handler) show(w http.ResponseWriter, r *http.Request) {
	got, view := h.open(r)
	if view == nil {
		view = &View{State: StateConfirm, Text: ConfirmText(got.link.Title), Action: Prefix + got.token}
	}
	h.write(w, r, *view)
}

func (h *Handler) write(w http.ResponseWriter, r *http.Request, view View) {
	if view.State == stateInvalid {
		headers(w)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(view.Text + "\n"))
		return
	}
	render(w, r, h.page, view)
}

// answer takes the one POST a person makes with a button. A high-risk approval goes to the full page instead.
func (h *Handler) answer(w http.ResponseWriter, r *http.Request) {
	got, view := h.open(r)
	decision, valid := h.decision(w, r)
	switch {
	case view != nil:
		h.write(w, r, *view)
	case !valid:
		h.write(w, r, View{State: StateConfirm, Text: ConfirmText(got.link.Title), Action: Prefix + got.token})
	case got.link.High:
		h.write(w, r, h.challenge(r.Context(), got, decision))
	default:
		h.write(w, r, h.record(r.Context(), got, decision, nil))
	}
}

func (h *Handler) decision(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, formLimit)
	if r.ParseForm() != nil {
		return "", false
	}
	return decisionOf(r.PostForm.Get("decision"))
}

// record spends the link and answers through the engine; the second submit of a link records nothing new.
func (h *Handler) record(ctx context.Context, got opened, decision string, signed *stepup.Signed) View {
	first, err := h.options.Spent.Spend(ctx, got.link.ID, got.link.Expires)
	if err != nil || !first {
		return h.after(got, nil)
	}
	identity, _ := answering.Who(h.options.People, got.link.To)
	verified := answering.Verified{
		Answer:   store.Answer{Decision: decision, Via: Via},
		Identity: identity,
		SignedIn: personOf(signed),
	}
	if _, err := h.options.Answers.AnswerVerified(got.link.Approval, verified); err != nil {
		return h.after(got, err)
	}
	return View{State: StateSuccess, Text: SuccessText(decision, got.link.Title, got.approval.RunID)}
}

// after is the view once an answer was not recorded: the existing answer when there is one, else why.
func (h *Handler) after(got opened, err error) View {
	if now, readErr := h.options.Approvals.Approval(got.link.Approval); readErr == nil &&
		(now.Status == store.ApprovalApproved || now.Status == store.ApprovalDeclined) {
		return View{State: StateAnswered, Text: AnsweredText(now)}
	}
	switch {
	case errors.Is(err, store.ErrApprovalExpired):
		return View{State: StateExpired, Text: ExpiredText}
	case errors.Is(err, approvers.ErrIneligible) || errors.Is(err, approvers.ErrStarter) ||
		errors.Is(err, store.ErrNoSuchSlot):
		return View{State: StateWrong, Text: WrongText}
	default:
		return View{State: StateUsed, Text: UsedText}
	}
}
