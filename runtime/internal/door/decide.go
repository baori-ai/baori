// Package door decides at the front door whether a call may start a run, and who the actor is. It is pure: it reads
// the route, the presented key, the connection and the time it is given, and the server and MCP act on its verdict.
package door

import (
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

// The sentences of a refusal. They name the next step and never which part failed.
const (
	NoKey     = "This call needs a valid key. Ask the project's owner for one, or make one with baori key:create."
	NotForKey = "This key may not make this call. Ask for a key that may, or see baori key:create."
)

// Call is what the door is shown: the bearer, if any, and whether the connection comes from this machine.
type Call struct {
	Bearer   string
	Loopback bool
	Now      time.Time
}

// Verdict is the door's answer: a status of 0 lets the call through as the actor.
type Verdict struct {
	Status     int
	Sentence   string
	RetryAfter time.Duration
	Actor      events.Actor
	Key        keys.Key
	Dev        bool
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
}

func refused(status int, sentence string) Verdict {
	return Verdict{Status: status, Sentence: sentence}
}

// Identify checks the bearer alone: the dev key in fakes mode from this machine, or a named key that has not expired.
// The dev key is public, so a call from another machine never passes with it.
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
	if err != nil || !found {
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

// MayRun says whether an identified caller may start an agent through a route.
func (v Verdict) MayRun(route entries.Route) bool {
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
	verdict := d.Identify(call)
	if !verdict.Passed() {
		return verdict
	}
	if !verdict.MayRun(route) {
		return refused(http.StatusForbidden, NotForKey)
	}
	who := "dev"
	if !verdict.Dev {
		who = "key:" + verdict.Key.Name
	}
	ok, wait, err := d.Limiter.take(who, route, call.Now, true)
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
