package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func tallyOf(t *testing.T) SQLTally {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "run.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, _, q := s.TableParts()
	return SQLTally{DB: db, Q: q}
}

func seed(t *testing.T, tally SQLTally) {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tally.DB.ExecContext(context.Background(), tally.Q(query), args...); err != nil {
			t.Fatal(err)
		}
	}
	evidence := `{"reason":"` + canary + `","rationale":"` + canary + `","runs":[],"roles":[],"data":{}}`
	for i, state := range []string{"waiting", "proposed", "approved", "applied", "refused", "not-answered", "failed"} {
		exec(`INSERT INTO learning_lessons (tenant, id, agent, agent_version, kind, path, text, target, evidence,
			expects, confidence, fingerprint, state, created, updated) VALUES (?, ?, 'refund', 'v1', 'knowledge', 'data',
			?, 'faq', ?, 'works', 0.5, ?, ?, 1, 1)`,
			tenant, "L-"+state, canary, evidence, "fp-"+state+string(rune('a'+i)), state)
	}
	exec(`INSERT INTO learning_lessons (tenant, id, agent, agent_version, kind, path, text, target, evidence, expects,
		confidence, fingerprint, state, created, updated) VALUES ('acme', 'L-other', 'refund', 'v1', 'knowledge', 'data',
		?, 'faq', ?, 'works', 0.5, 'fp-other', 'refused', 1, 1)`, canary, evidence)
	version := func(entry string, n int, origin, state string) {
		exec(`INSERT INTO entry_versions (tenant, family, set_name, entry, version, body, origin, state, evidence, at)
			VALUES (?, 'knowledge', 'faq', ?, ?, ?, ?, ?, ?, 1)`,
			tenant, entry, n, `"`+canary+`"`, origin, state, `["`+canary+`"]`)
	}
	version("live", 1, "learned", "approved")
	version("undone", 1, "learned", "approved")
	version("undone", 2, "learned", "waiting")
	version("person", 1, "person", "approved")
	version("twice", 1, "learned", "approved")
	version("twice", 2, "learned", "approved")
}

// @obligation AC-49
// TestCountsCarryNoContent proves the counts carry only each agent's switch and the counts of waiting, approved,
// refused, not answered and live, and never a word of the business content they count.
func TestCountsCarryNoContent(t *testing.T) {
	tally := tallyOf(t)
	seed(t, tally)
	switches := learningtest.NewSwitches()
	on := learning.Switch{Agent: agentRefund, On: true, By: canary, At: now()}
	if err := switches.Set(context.Background(), tenant, on); err != nil {
		t.Fatal(err)
	}
	d := Deps{
		Tally: tally, Switches: switches, Clock: now,
		Agents: func() []string { return []string{agentRefund, agentSupport} },
	}
	got := call(context.Background(), Handler(d), http.MethodGet, "/api/learning/counts", nil)
	if got.Code != http.StatusOK || strings.Contains(got.Body.String(), canary) ||
		strings.Contains(got.Body.String(), "CANARY") {
		t.Fatalf("the counts answered %d %s", got.Code, got.Body)
	}
	checkCounts(t, got.Body.Bytes())
	checkCountFields(t, got.Body.Bytes())
}

func checkCounts(t *testing.T, body []byte) {
	t.Helper()
	var counts Counts
	if err := json.Unmarshal(body, &counts); err != nil {
		t.Fatal(err)
	}
	want := Counts{
		Agents:  []AgentSwitch{{Agent: agentRefund, On: true}, {Agent: agentSupport}},
		Lessons: LessonCounts{Waiting: 2, Approved: 2, Refused: 1, NotAnswered: 1}, Live: 2, At: now(),
	}
	if counts.Lessons != want.Lessons || counts.Live != want.Live || !counts.At.Equal(now()) ||
		len(counts.Agents) != 2 || counts.Agents[0] != want.Agents[0] || counts.Agents[1] != want.Agents[1] {
		t.Errorf("the counts are %+v, want %+v", counts, want)
	}
}

func checkCountFields(t *testing.T, body []byte) {
	t.Helper()
	var fields map[string]any
	_ = json.Unmarshal(body, &fields)
	for name := range fields {
		if name != "agents" && name != "lessons" && name != "live" && name != "at" {
			t.Errorf("the counts carry a field %s", name)
		}
	}
}

type brokenTally struct {
	lessons, live error
}

func (b brokenTally) Lessons(context.Context, string) (map[learning.State]int, error) {
	return map[learning.State]int{}, b.lessons
}

func (b brokenTally) Live(context.Context, string) (int, error) { return 0, b.live }

type brokenSwitches struct{ learning.Switches }

func (brokenSwitches) Get(context.Context, string, string) (learning.Switch, error) {
	return learning.Switch{}, errors.New("switches unreadable")
}

func TestCountsFailWholeNeverPartly(t *testing.T) {
	agents := func() []string { return []string{agentRefund} }
	for name, d := range map[string]Deps{
		"lessons":  {Tally: brokenTally{lessons: errors.New("down")}, Agents: agents},
		"live":     {Tally: brokenTally{live: errors.New("down")}, Agents: agents},
		"switches": {Tally: brokenTally{}, Switches: brokenSwitches{}, Agents: agents},
	} {
		if got := call(context.Background(), Handler(d), http.MethodGet, "/api/learning/counts", nil); got.Code != 500 {
			t.Errorf("%s: a failure answered %d %s", name, got.Code, got.Body)
		}
	}
	closed := tallyOf(t)
	_ = closed.DB.Close()
	if _, err := closed.Lessons(context.Background(), tenant); err == nil {
		t.Error("a closed store counted lessons")
	}
	if _, err := closed.Live(context.Background(), tenant); err == nil {
		t.Error("a closed store counted live entries")
	}
}
