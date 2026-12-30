package server

import (
	"errors"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/server/guarded"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/subjects"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// crossOrigin is the sentence a cross-origin browser request is refused with.
const crossOrigin = "a request from another origin is refused"

// protect refuses what a web page could send to a guard on this machine, because an approver's name is only as good as
// the guard being local: a Host that is not loopback (DNS rebinding), a cross-origin browser request, and a POST that
// is not JSON (a form or text body needs no preflight).
func (s *Server) protect(next http.Handler) http.Handler {
	origins := http.NewCrossOriginProtection()
	origins.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.options.Controls != nil {
			s.options.Controls.RefuseCrossSite(r, crossOrigin)
		}
		writeSentence(w, http.StatusForbidden, crossOrigin)
	}))
	checked := origins.Handler(requireJSON(next))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.options.AllowRemote && !loopbackHost(r.Host) {
			writeSentence(w, http.StatusForbidden, "this guard answers on a loopback address only, not on "+r.Host)
			return
		}
		checked.ServeHTTP(w, r)
	})
}

// mounts adds the routes a guard serves only when it is given what they need.
func (s *Server) mounts(mux routeMux) {
	if s.options.Subjects != nil {
		mux.Handle(guarded.PatternSubjects,
			s.Guard(guarded.PatternSubjects, subjects.Handler(s.options.Subjects, s.personalDataOf)))
	}
	if s.options.Syncs != nil {
		mux.Handle("POST /api/knowledge/sync/{step}",
			syncs.Handler(s.options.Syncs, func(r *http.Request) bool { return callerOf(r).full() }))
	}
	if s.options.SignIns != nil {
		mux.Handle(signInPrefix, s.options.SignIns.Handler())
		mux.Handle(signin.OwnerPrefix, s.Guard(guarded.PatternSignIn, s.options.SignIns.Owner(ownerOf)))
	}
	if s.options.Console != nil {
		mux.Handle(console.Prefix, s.options.Console.Handler())
		s.mountStepUp(mux)
	}
	if s.tickets != nil {
		mux.Handle("POST "+tickets.Path, s.throttled(s.tickets))
	}
	if s.callbacks != nil {
		mux.Handle("POST "+callback.Path+"{connection}", s.throttled(s.callbacks))
	}
	if s.options.Controls != nil {
		mux.Handle(controls.Path, s.options.Controls.Handler(controller))
		mux.Handle(controls.Path+"/", s.Guard(guarded.PatternControls, s.options.Controls.Handler(controller)))
	}
	if s.options.Door.Callers != nil {
		mux.HandleFunc("GET "+callers.MetadataPath, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, s.options.Door.Callers.Metadata())
		})
	}
}

// mounted is one handler Mount was given.
type mounted struct {
	pattern string
	handler http.Handler
}

// mountAll registers what Mount was given and panics on a pattern given twice.
func (s *Server) mountAll(mux routeMux) {
	seen := map[string]bool{}
	for _, m := range s.mounted {
		if seen[m.pattern] {
			panic("server: the pattern " + m.pattern + " is mounted twice") //nolint:forbidigo // FR-3 freezes this panic
		}
		seen[m.pattern] = true
		mux.Handle(m.pattern, m.handler)
	}
}

// controller names the caller of the controls API as the door verified it.
func controller(r *http.Request) controls.Caller {
	who := callerOf(r)
	return controls.Caller{Who: who.who(), Operator: who.full()}
}

// ticketRoute is the bucket shape of the ticket answers: the front door's public limit per caller address.
func ticketRoute() entries.Route {
	return entries.Route{
		Kind: "ticket", Address: tickets.Path,
		RateLimit: &entries.RateLimit{Count: door.HintPerMinute, Per: "min"},
	}
}

// throttled spends a token of the caller's ticket bucket before the token is read, so guessing tokens is slow.
func (s *Server) throttled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, wait := s.options.Door.Limiter.Allow(addressOf(r), ticketRoute(), s.now())
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Seconds()+0.5))))
			writeSentence(w, http.StatusTooManyRequests, "too many ticket answers from this address, try again later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CrossSite refuses a change a console session sends from another site.
const CrossSite = "This change came from another site. Answer from the console itself."

// NotApprover refuses a signed-in person approvers.json does not map by issuer and subject.
const NotApprover = "You are signed in, but approvers.json names no approver with your issuer and subject."

// signedInOr gives a refused key verdict's place to a console session when no key was presented: the person the
// session names, refused 403 for a change from another site. Any other verdict is given back as it is.
func (s *Server) signedInOr(r *http.Request, verdict door.Verdict) door.Verdict {
	if verdict.Passed() || s.options.Console == nil || door.Bearer(r.Header.Get("Authorization")) != "" {
		return verdict
	}
	person, found := s.options.Console.Session(r)
	if !found {
		return verdict
	}
	if refusal, blocked := s.consoleRefusal(r, &person); blocked {
		return refusal
	}
	return door.Verdict{Actor: person.Actor(), Person: &person}
}

// consoleRefusal re-reads the live permission snapshot per request and refuses a console session that fails closed: a
// change from another site, a read a non-approver may not see, or a change by a person whose permission was removed.
func (s *Server) consoleRefusal(r *http.Request, person *callers.Person) (door.Verdict, bool) {
	write := r.Method != http.MethodGet
	if write && !s.options.Console.SameSite(r) {
		return door.Verdict{Status: http.StatusForbidden, Sentence: CrossSite}, true
	}
	if r.Method == http.MethodGet && listing(r.URL.Path) && !s.mapped(person) {
		return door.Verdict{Status: http.StatusForbidden, Sentence: NotMapped}, true
	}
	if write && !s.mapped(person) {
		return door.Verdict{Status: http.StatusForbidden, Sentence: NotApprover}, true
	}
	return door.Verdict{}, false
}

// NotMapped tells a signed-in person approvers.json does not map why the console lists nothing for them.
const NotMapped = "You are signed in, but approvers.json names no approver with your issuer and subject, " +
	"so the console shows you no approvals, messages or runs. Ask the owner to add you to approvers.json."

// listing says whether a path is one of the console's lists of approvals, parked writes, outbox messages and runs,
// shown only to a mapped approver.
func listing(path string) bool {
	name, found := strings.CutPrefix(path, "/api/")
	return found && slices.Contains([]string{"approvals", "parked", "outbox", "runs"}, name)
}

// mapped says whether a signed-in person is an approver approvers.json names by issuer and subject.
func (s *Server) mapped(person *callers.Person) bool {
	if person == nil {
		return false
	}
	_, found, err := s.options.Approvers.LookupUser(person.Issuer, person.Subject)
	return err == nil && found
}

// StaleOperator refuses an operator action from a marked person whose sign-in is older than the window.
const StaleOperator = "Your sign-in is older than the operator window, so this operator action was not applied. " +
	"Sign in again in the console, then press the button again."

// callerFor is the caller a verdict names, operator when its signed-in person carries the operator mark in
// approvers.json and signed in inside the console's window, and logs each operator action such a person asks for. It
// says stale when a marked person outside the window asks for an operator action, which is then refused and applies
// nothing.
func (s *Server) callerFor(r *http.Request, verdict door.Verdict) (caller, bool) {
	who := caller{verdict: verdict}
	if verdict.Person == nil || s.options.Console == nil || !s.marked(verdict.Person) {
		return who, false
	}
	who.operator = answering.Fresh(verdict.Person, s.options.Console.Window(), s.now())
	if who.operator && operatorAction(r) {
		s.options.Logger.Info("a marked console operator asked for an operator action", slog.String("who", who.who()),
			slog.String("route", r.Method+" "+r.URL.Path), slog.Time("at", s.now()))
	}
	return who, !who.operator && operatorAction(r)
}

// marked says whether approvers.json marks a signed-in person as an operator. Only this file is read, so a mark a
// token or the browser claims counts for nothing, and the check needs no issuer to answer.
func (s *Server) marked(person *callers.Person) bool {
	who, found, err := s.options.Approvers.LookupUser(person.Issuer, person.Subject)
	return err == nil && found && who.Operator
}

// operatorAction says whether a request asks for what only an operator may do: reload, workers, or applying a
// control, undo, release or cancel.
func operatorAction(r *http.Request) bool {
	return r.Method != http.MethodGet &&
		(door.OperatorOnly(r.URL.Path) || strings.HasPrefix(r.URL.Path, controls.Path+"/"))
}

// refuseStale answers 403 with the fresh sign-in address, which returns the person to the page they came from.
func (s *Server) refuseStale(w http.ResponseWriter, r *http.Request, who caller) {
	s.options.Logger.Info("an operator action was refused for a stale sign-in", slog.String("who", who.who()),
		slog.String("route", r.Method+" "+r.URL.Path), slog.Time("at", s.now()))
	writeSentence(w, http.StatusForbidden, StaleOperator, "signIn", console.StartPath+"?fresh=1")
}

// addressOf is the caller's address as the connection shows it, without the port, or the address a proxy on this
// machine named for it.
func addressOf(r *http.Request) string {
	if caller, named := proxied.Caller(r); named {
		return caller.String()
	}
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return address.Addr().Unmap().String()
}

// answerSignedIn takes a console answer from a signed-in person: the person must map to an approver by issuer and
// subject, and the answer is recorded under that identity, verified, with the sign-in beside it.
func (s *Server) answerSignedIn(w http.ResponseWriter, r *http.Request, person callers.Person) {
	stepUp, taken := s.stepUpAnswer(w, r, &person)
	if !taken {
		return
	}
	req, read := decodeAnswer(w, r)
	if !read {
		return
	}
	who, found, err := s.options.Approvers.LookupUser(person.Issuer, person.Subject)
	if err != nil || !found {
		writeSentence(w, http.StatusForbidden, NotApprover)
		return
	}
	approval, err := s.options.Engine.AnswerVerified(r.PathValue("id"), engine.Verified{
		Identity: who, SignedIn: &person, Window: s.options.Console.Window(), Answer: store.Answer{
			Decision: req.Decision, Change: req.Change, Comment: req.Comment, Via: "console", Revision: req.Revision,
		},
	})
	if errors.Is(err, answering.ErrReconfirm) && stepUp.Bound() {
		stepUp.Ask(w, r)
		return
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

// stepUpAnswer binds a console answer to its approval and body, redeems the challenge a retried answer carries, and
// marks the person as confirmed for it, answering and saying false when the answer is refused.
func (s *Server) stepUpAnswer(w http.ResponseWriter, r *http.Request, person *callers.Person) (guarded.Answer, bool) {
	stepUp, err := guarded.NewAnswer(s.options.StepUp, r, r.PathValue("id"), person.Name())
	if err != nil {
		writeSentence(w, http.StatusBadRequest, "the answer could not be read")
		return guarded.Answer{}, false
	}
	confirmed, refused := stepUp.Redeem(r)
	if refused != nil {
		stepup.Refuse(w, refused)
		return guarded.Answer{}, false
	}
	if confirmed {
		person.Confirmed = s.now()
	}
	person.ActionBound = stepUp.Bound()
	return stepUp, true
}

// SignIns is the guard's hosted sign-in as a guard mounts it: the pages a person opens, and the owner's commands.
type SignIns interface {
	Handler() http.Handler
	Owner(caller signin.Caller) http.Handler
}

// ownerOf names the caller of an owner's route and says whether it has full access.
func ownerOf(r *http.Request) (string, bool) {
	found := callerOf(r)
	return found.who(), found.full()
}

// personalDataOf names the caller of a subject route and says whether it may show, erase or correct a subject: a key
// holding personal-data, the dev key in fakes mode, or a signed-in person approvers.json marks with personalData, whose
// every action the step-up gate in front of the route has just confirmed. With no gate no person may. Operator never
// implies it.
func (s *Server) personalDataOf(r *http.Request) (string, bool) {
	found := callerOf(r)
	if person := found.verdict.Person; person != nil {
		who, known, err := s.options.Approvers.LookupUser(person.Issuer, person.Subject)
		return found.who(), err == nil && known && who.PersonalData && s.options.StepUp != nil
	}
	return found.who(), keys.MayHandlePersonalData(found.verdict.Key, found.verdict.Dev, s.options.Door.Live)
}

// Owner names the caller of a mounted owner's route and says whether it has full access, the same check the owner's
// sign-in routes make, with no step-up, as the delivery resend route takes it.
func (s *Server) Owner(r *http.Request) (string, bool) {
	return ownerOf(r)
}

// signInPrefix is where the sign-in pages live: outside the entries front door, since a personal link is what admits
// a person, and posted as forms from the page itself.
const signInPrefix = "/sign-in/"

// formMedia is the media type of a form body.
const formMedia = "application/x-www-form-urlencoded"

func requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !isJSON(r.Header.Get("Content-Type")) && !isAnswer(r) && !isWebhookForm(r) &&
			!isSignInForm(r) && !strings.HasPrefix(r.URL.Path, tickets.Path) && !mailconfirm.IsForm(r) {
			writeSentence(w, http.StatusUnsupportedMediaType, "a POST must have the content type application/json")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isAnswer says a POST is a form-encoded answer of an approval channel, the one way Slack sends a press.
func isAnswer(r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	return err == nil && media == formMedia && len(parts) == 3 && parts[0] == "webhooks" &&
		parts[2] == "answers"
}

// isWebhookForm says a POST is a form-encoded delivery to one webhook, as Twilio and Mollie's classic webhook send it:
// exactly /webhooks/<name>. The webhook door still checks the signature before it reads the body, and cross-origin
// protection still runs in front of this check.
func isWebhookForm(r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	name, found := strings.CutPrefix(r.URL.Path, "/webhooks/")
	return err == nil && media == formMedia && found && name != "" &&
		!strings.Contains(name, "/")
}

// isSignInForm says a POST is a sign-in page's own form.
func isSignInForm(r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && media == formMedia && strings.HasPrefix(r.URL.Path, signInPrefix)
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	return err == nil && media == "application/json"
}

func loopbackHost(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	if name == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(name)
	return err == nil && address.Unmap().IsLoopback()
}
