package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"
)

// TeachLimit is the largest correction body the teach action reads.
const TeachLimit = 64 << 10

// agentName is an agent's name as learning.json writes it.
var agentName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// Correction is what a person taught on one run: the agent, the run, the corrected value and who taught it.
type Correction struct {
	ID         string          `json:"id"`
	Agent      string          `json:"agent"`
	Run        string          `json:"run"`
	Correction json.RawMessage `json:"correction"`
	TaughtBy   string          `json:"taughtBy"`
	At         time.Time       `json:"at"`
}

// TeachStore keeps a correction a person taught.
type TeachStore interface {
	Keep(ctx context.Context, tenant string, c Correction) error
}

// Starter starts Momo's teach entry for the correction's agent at once, started by the person who taught it, so the
// run's starter rule keeps them from answering what it proposes. It gives Momo's run id.
type Starter interface {
	Teach(ctx context.Context, tenant string, c Correction) (string, error)
}

// ErrBadCorrection refuses a correction that does not name an agent, a run and an object of corrected values.
var ErrBadCorrection = errors.New("a correction names the agent, the run and an object of the corrected values")

type teachRequest struct {
	Agent      string          `json:"agent"`
	Run        string          `json:"run"`
	Correction json.RawMessage `json:"correction"`
}

func readCorrection(r *http.Request) (teachRequest, error) {
	var req teachRequest
	body, err := io.ReadAll(io.LimitReader(r.Body, TeachLimit+1))
	if err != nil || len(body) > TeachLimit || json.Unmarshal(body, &req) != nil {
		return req, ErrBadCorrection
	}
	var values map[string]any
	if !agentName.MatchString(req.Agent) || req.Run == "" || json.Unmarshal(req.Correction, &values) != nil ||
		len(values) == 0 {
		return req, ErrBadCorrection
	}
	return req, nil
}

// teach keeps a person's correction of one run and starts Momo's teach entry for that agent at once.
func (d Deps) teach(w http.ResponseWriter, r *http.Request) {
	person, ok := d.person(r)
	if !ok {
		writeError(w, ErrNoPerson)
		return
	}
	req, err := readCorrection(r)
	if err != nil {
		writeSentence(w, http.StatusBadRequest, err.Error())
		return
	}
	tenant := d.tenant(r)
	c := Correction{
		ID: d.IDs(), Agent: req.Agent, Run: req.Run, Correction: req.Correction, TaughtBy: person, At: d.Clock(),
	}
	if err := d.Teach.Keep(r.Context(), tenant, c); err != nil {
		writeError(w, err)
		return
	}
	run, err := d.Starter.Teach(r.Context(), tenant, c)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"correction": c.ID, "run": run})
}
