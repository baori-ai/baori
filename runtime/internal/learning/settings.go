package learning

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// The defaults and bounds of the learning settings, as learning-settings.json gives them.
const (
	SettingsFormat       = 1
	DefaultDay           = "monday"
	DefaultHour          = 9
	DefaultBudgetShare   = 0.1
	MaxBudgetShare       = 0.1
	DefaultAnomalyFactor = 2.0
	DefaultWeeks         = 4
	DefaultFleetTop      = 5
	// RunPage is how many runs one scan page reads, the run search's page size.
	RunPage = store.PageSize
)

// AgentList is which agents Momo learns from: every agent, written "all", or the named ones.
type AgentList struct {
	All   bool
	Names []string
}

// MarshalJSON writes "all" or the list of names.
func (a AgentList) MarshalJSON() ([]byte, error) {
	if a.All {
		return []byte(`"all"`), nil
	}
	return json.Marshal(append([]string{}, a.Names...))
}

// UnmarshalJSON reads "all" or a list of names, refusing anything else.
func (a *AgentList) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte(`"all"`)) {
		*a = AgentList{All: true}
		return nil
	}
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		return fmt.Errorf("agents is \"all\" or a list of agent names: %w", err)
	}
	*a = AgentList{Names: names}
	return nil
}

// Schedule is when Momo's weekly run starts, in the business zone.
type Schedule struct {
	Day  string `json:"day"`
	Hour int    `json:"hour"`
	Zone string `json:"zone"`
}

// Surprising is what counts as surprising for one agent, tuned only by the named roles.
type Surprising struct {
	AnomalyFactor float64      `json:"anomalyFactor,omitempty"`
	Signals       []SignalKind `json:"signals,omitempty"`
}

// Settings is .baori/learning.json, as learning-settings.json gives it. Tickets is the ticket connection, nil when
// none is set and the brief is offered on the console instead.
type Settings struct {
	Format        int                   `json:"format"`
	Agents        AgentList             `json:"agents"`
	Schedule      Schedule              `json:"schedule"`
	BudgetShare   float64               `json:"budgetShare"`
	AnomalyFactor float64               `json:"anomalyFactor"`
	Weeks         int                   `json:"weeks"`
	FleetTop      int                   `json:"fleetTop"`
	Tickets       *string               `json:"tickets"`
	Tuners        []string              `json:"tuners"`
	Surprising    map[string]Surprising `json:"surprising,omitempty"`
}
