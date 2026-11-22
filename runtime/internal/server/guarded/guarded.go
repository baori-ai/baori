// Package guarded is the guard's table of routes that change secrets, production, deploys, approvers, cloud accounts
// or a person's data, each wrapped by the step-up gate's Require for its kind, so a person signed in to the console
// confirms that exact action every time. A route mounted later is wrapped the same way with Wrap.
package guarded

import (
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
)

// KindOf names the kind a call on a guarded route is, or says the call is not a guarded action, as a read is not.
type KindOf func(r *http.Request) (stepup.Kind, bool)

// Route is one guarded route: its ServeMux pattern, the kind of each call and the target the action names.
type Route struct {
	Pattern string
	Kind    KindOf
	Target  func(r *http.Request) string
}

// The patterns of the guard's own guarded routes.
const (
	PatternReload   = "POST /api/reload"
	PatternSubjects = "POST /api/subjects/{action}"
	PatternControls = "/api/controls/"
	PatternSignIn   = signInPrefix
	signInPrefix    = "/api/sign-in/"
	// PatternLearnedUndo writes a learned entry's previous version as a new version.
	PatternLearnedUndo = "POST /api/learning/learned/{id}/undo"
	// PatternLearningSwitch switches Momo on or off.
	PatternLearningSwitch = "POST /api/learning/switch"
)

// Always is the kind of every call on a route.
func Always(kind stepup.Kind) KindOf {
	return func(*http.Request) (stepup.Kind, bool) { return kind, true }
}

// Path is the target of a call: its path.
func Path(r *http.Request) string {
	return r.URL.Path
}

// subjectKinds maps a subject action to its kind: show, erase and correct a person's data.
func subjectKinds() map[string]stepup.Kind {
	return map[string]stepup.Kind{
		"show": stepup.KindSubjectShow, "erase": stepup.KindSubjectErase, "correct": stepup.KindSubjectCorrect,
	}
}

func subjectKind(r *http.Request) (stepup.Kind, bool) {
	kind, found := subjectKinds()[r.PathValue("action")]
	return kind, found
}

// controlKind is a production change for every control applied; a read of the records is no action.
func controlKind(r *http.Request) (stepup.Kind, bool) {
	return stepup.KindProductionChange, r.Method == http.MethodPost
}

// signInKind is a secret change for the owner's sign-in commands that mint a link or withdraw a credential.
func signInKind(r *http.Request) (stepup.Kind, bool) {
	verb := strings.TrimPrefix(r.URL.Path, signInPrefix)
	return stepup.KindSecret, r.Method == http.MethodPost && (verb == "withdraw" || verb == "link")
}

// Routes is the guard's own guarded routes.
func Routes() []Route {
	return []Route{
		{Pattern: PatternReload, Kind: Always(stepup.KindProductionChange), Target: Path},
		{Pattern: PatternSubjects, Kind: subjectKind, Target: Path},
		{Pattern: PatternControls, Kind: controlKind, Target: Path},
		{Pattern: PatternSignIn, Kind: signInKind, Target: Path},
		{Pattern: PatternLearnedUndo, Kind: Always(stepup.KindProductionChange), Target: Path},
		{Pattern: PatternLearningSwitch, Kind: Always(stepup.KindProductionChange), Target: Path},
	}
}

// Find gives the guarded route of a pattern.
func Find(pattern string) (Route, bool) {
	for _, route := range Routes() {
		if route.Pattern == pattern {
			return route, true
		}
	}
	return Route{}, false
}

// Caller names who makes a call: the console person with when and how they signed in, or, for a call carrying a key
// rather than a console session, the key's name.
type Caller func(r *http.Request) (person stepup.Signed, console bool, key string)

// Wrap guards a handler with the gate for the route's kinds: a call by a console person on a guarded action meets
// Require for its kind with that person in its context. A call carrying an operator key, a separate machine credential
// with its own permissions and revocation checked by the door, has no sign-in to step up: it goes through and its
// guarded action is audited by the key's name. A call that is no guarded action, and a guard with no gate, go straight
// through.
func Wrap(gate *stepup.Gate, route Route, caller Caller, next http.Handler) http.Handler {
	if gate == nil {
		return next
	}
	guarded := map[stepup.Kind]http.Handler{}
	for _, kind := range stepup.Kinds() {
		guarded[kind] = gate.Require(kind, route.Target)(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, action := route.Kind(r)
		person, console, key := caller(r)
		if !action || !console {
			if action && kind.Valid() && key != "" {
				gate.AuditKeyed(key, kind, route.Target(r))
			}
			next.ServeHTTP(w, r)
			return
		}
		require, listed := guarded[kind]
		if !listed {
			http.Error(w, "this action is not on the closed list of guarded kinds", http.StatusForbidden)
			return
		}
		require.ServeHTTP(w, r.WithContext(stepup.WithSigned(r.Context(), person)))
	})
}
