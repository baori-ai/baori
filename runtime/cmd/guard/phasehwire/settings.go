package phasehwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/learning"
)

// The settings files baori build writes beside connections.json, each only when its config file is declared.
const (
	LearningFile = "learning.json"
	BrainFile    = "brain.json"
)

// DefaultLearning is the learning settings with nothing declared: every default of FR-6, tickets on the console.
func DefaultLearning() learning.Settings {
	return learning.Settings{
		Format: 1, Agents: learning.AgentList{All: true},
		Schedule:    learning.Schedule{Day: learning.DefaultDay, Hour: learning.DefaultHour, Zone: "UTC"},
		BudgetShare: learning.DefaultBudgetShare, AnomalyFactor: learning.DefaultAnomalyFactor,
		Weeks: learning.DefaultWeeks, FleetTop: learning.DefaultFleetTop,
	}
}

// ReadSettings reads .baori/learning.json and .baori/brain.json from the folder of the compiled files. A missing file
// is the defaults; a file that does not read stops the guard with its sentence.
func ReadSettings(dir string) (learning.Settings, brain.Settings, error) {
	learned := DefaultLearning()
	brained := brain.Settings{Format: brain.SettingsFormat, Kinds: map[string]brain.KindSettings{}}
	return learned, brained, errors.Join(read(filepath.Join(dir, LearningFile), &learned),
		read(filepath.Join(dir, BrainFile), &brained))
}

func read(path string, into any) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		return fmt.Errorf("guard serve: %s does not read (%w); run baori build", path, err)
	}
	return nil
}

// TablesOf gives a store's version 14 table parts, and nil for a store that keeps none.
func TablesOf(kept any) Tables {
	tables, ok := kept.(Tables)
	if !ok {
		return nil
	}
	return tables
}

// WebhookOf finds the webhook route a connection signs its deliveries for, in the routes the guard serves now.
func WebhookOf(table func() *entries.Table) func(connection string) (entries.Route, bool) {
	return func(connection string) (entries.Route, bool) {
		for _, route := range table().OfKind(entries.KindWebhook) {
			if route.Signing != nil && route.Signing.Connection == connection {
				return route, true
			}
		}
		return entries.Route{}, false
	}
}
