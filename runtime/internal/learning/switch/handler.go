package momoswitch

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/server/guarded"
)

// The patterns this package's handler serves; the guard mounts the switch behind step-up.
const (
	PatternSetup  = "GET /api/learning/setup"
	PatternSwitch = guarded.PatternLearningSwitch
)

// Console is where a request comes from: the person signed in, and the tenant.
type Console struct {
	// Who gives the person signed in to the console, and false when none is.
	Who func(r *http.Request) (string, bool)
	// Tenant names the tenant of a request; the default tenant when nil.
	Tenant func(r *http.Request) string
}

func (c Console) tenantOf(r *http.Request) string {
	if c.Tenant == nil {
		return "default"
	}
	return c.Tenant(r)
}

type switchBody struct {
	On    bool   `json:"on"`
	Agent string `json:"agent"`
}

// Handler serves the setup state and the switch. Switching is a production change the guard wraps in step-up; the
// handler itself refuses a call with no person and an attempt to switch on without a grant.
func Handler(d Deps, c Console) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(PatternSetup, func(w http.ResponseWriter, r *http.Request) {
		state, err := d.Status(r.Context(), c.tenantOf(r))
		answer(w, state, err, http.StatusOK)
	})
	mux.HandleFunc(PatternSwitch, func(w http.ResponseWriter, r *http.Request) {
		d.set(w, r, c)
	})
	return mux
}

func (d Deps) set(w http.ResponseWriter, r *http.Request, c Console) {
	person, signedIn := "", false
	if c.Who != nil {
		person, signedIn = c.Who(r)
	}
	var body switchBody
	if !signedIn || person == "" {
		refuse(w, http.StatusUnauthorized, "not-signed-in", "Sign in to the console to switch Momo.")
		return
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body) != nil {
		refuse(w, http.StatusBadRequest, "bad-request", `Send {"on": true} or {"on": false}, and an agent for one.`)
		return
	}
	tenant := c.tenantOf(r)
	if body.Agent == "" {
		body.Agent = learning.EveryAgent
	}
	if status, code, why := d.refusal(r.Context(), tenant, body); code != "" {
		refuse(w, status, code, why)
		return
	}
	err := d.Switches.Set(r.Context(), tenant, learning.Switch{Agent: body.Agent, On: body.On, By: person, At: d.now()})
	if err != nil {
		refuse(w, http.StatusInternalServerError, "switch-failed", "The switch could not be kept.")
		return
	}
	state, err := d.Status(r.Context(), tenant)
	answer(w, state, err, http.StatusOK)
}

func (d Deps) refusal(ctx context.Context, tenant string, body switchBody) (int, string, string) {
	if body.On {
		if grant := d.Entitlement.Momo(ctx, d.now()); !grant.Allowed {
			return http.StatusForbidden, grant.Reason, Why(grant.Reason)
		}
	}
	if body.Agent == learning.EveryAgent {
		return 0, "", ""
	}
	agents, err := d.Roster.Agents(ctx, tenant)
	if err != nil {
		return http.StatusInternalServerError, "roster-failed", "The agents could not be listed."
	}
	for _, agent := range agents {
		if agent.Agent == body.Agent {
			return 0, "", ""
		}
	}
	return http.StatusBadRequest, "unknown-agent", "No agent has that name."
}

func answer(w http.ResponseWriter, state State, err error, status int) {
	if err != nil {
		refuse(w, http.StatusInternalServerError, "setup-unreadable", "The Momo setup could not be read.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(state)
}

func refuse(w http.ResponseWriter, status int, code, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "why": why})
}
