package egret

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// @obligation EF-08
// TestEF08ObservedStateCarriesNoAIMark proves the observed state the connector writes has no AI mark block, no road
// block field names one, and the observed-state schema refuses a state that still sends it.
func TestEF08ObservedStateCarriesNoAIMark(t *testing.T) {
	raw, err := json.Marshal(roadObserved())
	if err != nil || strings.Contains(string(raw), "ai_mark") {
		t.Fatalf("got %s, %v, want no ai_mark block", raw, err)
	}
	blocks := reflect.TypeFor[RoadBlocks]()
	for i := range blocks.NumField() {
		if strings.Contains(blocks.Field(i).Tag.Get("json"), "ai_mark") {
			t.Fatalf("got the road block field %s, want none for the AI mark", blocks.Field(i).Name)
		}
	}
	state, _ := asJSONValue(t, roadObserved()).(map[string]any)
	state["ai_mark"] = []any{map[string]any{"environment": "staging", "releases_by_ai": 1}}
	if len(observedSchema(t).Validate(state)) == 0 {
		t.Fatal("got an ai_mark block accepted by the observed-state schema, want it refused")
	}
}

// @obligation UE-07
// TestUE07RoadBlocksOutOfShapeAreRefused proves Valid refuses each runtime road block out of its shape, as the
// observed-state schema does.
func TestUE07RoadBlocksOutOfShapeAreRefused(t *testing.T) {
	compiled := observedSchema(t)
	for name, change := range roadBlockCases() {
		t.Run(name, func(t *testing.T) {
			state := roadObserved()
			change(&state.RoadBlocks)
			if err := state.Valid(); err == nil {
				t.Fatalf("got %s accepted, want it refused", name)
			}
			if len(compiled.Validate(asJSONValue(t, state))) == 0 {
				t.Fatalf("got %s accepted by the schema, want the Go check and the schema to agree", name)
			}
		})
	}
}

// roadBlockCases are the road blocks out of their shape, each by the change that spoils a valid one.
func roadBlockCases() map[string]func(*RoadBlocks) {
	return map[string]func(*RoadBlocks){
		"a negative limit":            func(r *RoadBlocks) { r.Limits.Environments = -1 },
		"a negative removal time":     func(r *RoadBlocks) { r.RemovalsPending.EarliestFinalAt = -1 },
		"a fix-it name with spaces":   func(r *RoadBlocks) { r.FixIt[0].Environment = "two words" },
		"a negative fix-it count":     func(r *RoadBlocks) { r.FixIt[0].FailedTries = -1 },
		"a ceiling over 1000":         func(r *RoadBlocks) { r.TestEnvs[0].Ceiling = 1001 },
		"a ceiling state off the set": func(r *RoadBlocks) { r.TestEnvs[0].State = "stopped" },
		"a test env name off shape":   func(r *RoadBlocks) { r.TestEnvs[0].Environment = "-qa" },
		"a first contact with a name": func(r *RoadBlocks) {
			r.TestEnvs[0].FirstContact[0].Connection = "jane@example.test x"
		},
		"a first contact code off the const": func(r *RoadBlocks) { r.TestEnvs[0].FirstContact[0].Code = "held" },
		"a negative held count":              func(r *RoadBlocks) { r.TestEnvs[0].FirstContact[0].Held = -1 },
		"too many first contacts": func(r *RoadBlocks) {
			r.TestEnvs[0].FirstContact = make([]ObservedFirstContact, 257)
			for i := range r.TestEnvs[0].FirstContact {
				r.TestEnvs[0].FirstContact[i] = ObservedFirstContact{Connection: "c", Code: FirstContactHeld}
			}
		},
		"a stage off the set":         func(r *RoadBlocks) { r.Progress[0].Stage = "done" },
		"a progress digest off shape": func(r *RoadBlocks) { r.Progress[0].ReleaseDigest = releaseR1 },
		"a progress name off shape":   func(r *RoadBlocks) { r.Progress[0].Environment = "" },
		"a statement sequence of 0":   func(r *RoadBlocks) { r.Statement.Sequence = 0 },
		"a statement digest off shape": func(r *RoadBlocks) {
			r.Statement.Digest = digestUpper
		},
		"a negative statement time": func(r *RoadBlocks) { r.Statement.AppliedAt = -1 },
		"a negative c9 count":       func(r *RoadBlocks) { r.C9Refused.KeyRotations = -1 },
		"too many fix-it rows": func(r *RoadBlocks) {
			r.FixIt = make([]ObservedFixIt, 52)
			for i := range r.FixIt {
				r.FixIt[i] = ObservedFixIt{Environment: envStaging}
			}
		},
	}
}
