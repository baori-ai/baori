// Package door decides at the front door whether a call may start a run, and who the actor is. It is pure: it reads
// the route, the presented key, the connection and the time it is given, and the server and MCP act on its verdict.
package door

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

// The sentences of a refusal. They name the next step and never which part failed.
const (
	NoKey     = "This call needs a valid key. Ask the project's owner for one, or make one with baori key:create."
	NotForKey = "This key may not make this call. Ask for a key that may, or see baori key:create."
	NoSignIn  = "This call needs a valid sign-in. Sign in again with an issuer this entry lists, then call again."
	TooMany   = "Too many failed sign-ins from this address. Try again in %d seconds."
)

// Call is what the door is shown: the bearer, if any, whether the connection comes from this machine, the caller's
// address, which failed sign-ins are counted by, and whether the peers route landed the call in this process.
type Call struct {
	Bearer   string
	Loopback bool
	Now      time.Time
	Address  string
	Agent    bool
}

// Verdict is the door's answer: a status of 0 lets the call through as the actor.
type Verdict struct {
	Status     int
	Sentence   string
	RetryAfter time.Duration
	Actor      events.Actor
	Key        keys.Key
	Dev        bool
	Person     *callers.Person
	Challenge  string
}

// Passed says the call may go on.
func (v Verdict) Passed() bool {
	return v.Status == 0
}

// RetrySeconds is the whole seconds a caller waits, at least one.
func (v Verdict) RetrySeconds() int {
	return max(1, int(math.Ceil(v.RetryAfter.Seconds())))
}

// Door holds the keys, the limiter, the repeat records, whether the guard runs live, where the dev key is refused,
// the guard's public address, which a scheme signing the address reads the delivery's address from, and how a hint
// notice's item is read. A nil Fetch reads none, so a hint notice is keyed on its id alone, as on fakes.
type Door struct {
	Keys    *keys.Store
	Limiter *Limiter
	Repeats *Repeats
	Live    bool
	Public  string
	Fetch   Fetcher
	Callers *callers.Verifier
}

func refused(status int, sentence string) Verdict {
	return Verdict{Status: status, Sentence: sentence}
}

// Identify checks the bearer alone: the dev key in fakes mode from this machine, or a named key that has not expired.
// The dev key is public, so a call from another machine never passes with it. A key named with AgentPrefix passes only
// on a call the peers route landed, and that route passes only with such a key.
func (d *Door) Identify(call Call) Verdict {
	if call.Bearer == "" {
		return refused(http.StatusUnauthorized, NoKey)
	}
	if call.Bearer == keys.DevKey {
		if d.Live || !call.Loopback {
			return refused(http.StatusUnauthorized, NoKey)
		}
		return Verdict{Actor: events.Actor{Kind: events.ActorDev}, Dev: true}
	}
	key, found, err := d.Keys.Lookup(call.Bearer, call.Now)
	if err != nil || !found || strings.HasPrefix(key.Name, AgentPrefix) != call.Agent {
		return refused(http.StatusUnauthorized, NoKey)
	}
	return Verdict{Actor: events.Actor{Kind: events.ActorKey, Name: key.Name}, Key: key}
}

// GroupOf is the group a key's <group>:* permission must name to call a route.
func GroupOf(route entries.Route) string {
	if route.Auth.Scope != "" {
		return route.Auth.Scope
	}
	return route.Group
}

// MayRun says whether an identified caller may start an agent through a route. A signed-in person passes only the
// routes of its own kind that the door admitted it on.
func (v Verdict) MayRun(route entries.Route) bool {
	if v.Person != nil {
		return route.Auth.Kind == v.Person.Kind
	}
	return v.Dev || v.Key.MayRun(route.Agent, GroupOf(route))
}

// MayList says whether a caller sees a route listed: a known caller by what it may run, no key only public routes.
func (v Verdict) MayList(route entries.Route) bool {
	if v.Dev || v.Key.Name != "" {
		return v.MayRun(route)
	}
	return route.Public
}

// Admit decides one call on a route: a public route from this machine passes with no key as none; otherwise the key
// must be valid (401), may run the agent (403), and be within the route's window (429), counted only after the key.
func (d *Door) Admit(route entries.Route, call Call) Verdict {
	if call.Bearer == "" && route.Public && call.Loopback {
		return Verdict{Actor: events.Actor{Kind: events.ActorNone}}
	}
	if signedIn(route) {
		return d.admitPerson(route, call)
	}
	verdict := d.Identify(call)
	if !verdict.Passed() {
		return verdict
	}
	if !verdict.MayRun(route) {
		return refused(http.StatusForbidden, NotForKey)
	}
	return d.window(route, call, verdict)
}

// window spends one token of the caller's bucket on the route, counted only once the caller is known.
func (d *Door) window(route entries.Route, call Call, verdict Verdict) Verdict {
	ok, wait, err := d.Limiter.take(callerScope(verdict), route, call.Now, true)
	if err != nil {
		return refused(http.StatusServiceUnavailable, StoreDown)
	}
	if !ok {
		over := refused(http.StatusTooManyRequests, "")
		over.RetryAfter = wait
		over.Sentence = fmt.Sprintf("Too many calls with this key. Try again in %d seconds.", over.RetrySeconds())
		return over
	}
	return verdict
}

// failedSignIns is the bucket failed sign-ins from one caller address spend: ten a minute, so tokens cannot be tried
// in bulk. A good sign-in spends none.
func failedSignIns() entries.Route {
	return entries.Route{
		Kind: "sign-in", Address: "failed", RateLimit: &entries.RateLimit{Count: 10, Per: perMinute},
	}
}

func signedIn(route entries.Route) bool {
	return route.Auth.Kind == entries.AuthUser || route.Auth.Kind == entries.AuthClient
}

// admitPerson decides a call on a user or client route: an address over its failed sign-ins is 429 before the token
// is read, a token that does not verify for this route's kind and group is 401 with the challenge the kind gets, and
// a verified person is counted in the route's window as itself.
func (d *Door) admitPerson(route entries.Route, call Call) Verdict {
	address := "address:" + call.Address
	ok, wait, err := d.Limiter.take(address, failedSignIns(), call.Now, false)
	if err != nil {
		return refused(http.StatusServiceUnavailable, StoreDown)
	}
	if !ok {
		over := refused(http.StatusTooManyRequests, "")
		over.RetryAfter = wait
		over.Sentence = fmt.Sprintf(TooMany, over.RetrySeconds())
		return over
	}
	if d.Callers == nil {
		return refused(http.StatusUnauthorized, NoSignIn)
	}
	person, err := d.Callers.Verify(callers.Presented{
		Token: call.Bearer, Kind: route.Auth.Kind, Entry: route.Group, Now: call.Now,
	})
	if err != nil {
		_, _, _ = d.Limiter.take(address, failedSignIns(), call.Now, true)
		failed := refused(http.StatusUnauthorized, NoSignIn)
		failed.Challenge = d.Callers.Challenge(route.Auth.Kind)
		return failed
	}
	return d.window(route, call, Verdict{Actor: person.Actor(), Person: &person})
}

// Sees says whether a token lists a user or client route: it verifies for the route's kind and group. Listing
// spends no token of any bucket.
func (d *Door) Sees(route entries.Route, call Call) bool {
	if !signedIn(route) || d.Callers == nil || call.Bearer == "" {
		return false
	}
	_, err := d.Callers.Verify(callers.Presented{
		Token: call.Bearer, Kind: route.Auth.Kind, Entry: route.Group, Now: call.Now,
	})
	return err == nil
}
