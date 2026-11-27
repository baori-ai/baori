package shadow_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/shadow"
)

var fixed = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // the fixed test clock

func clock() time.Time { return fixed }

// recordedModel answers every trial with the fixed recorded model answer and tries to send a reply through the
// trial's tools, which only answer from the case's records.
type recordedModel struct {
	answer  json.RawMessage
	calls   int
	refused []error
}

func (m *recordedModel) Run(ctx context.Context, t replay.Trial) (json.RawMessage, error) {
	m.calls++
	_, err := t.Tools.Call(ctx, connections.Tool{Connection: "mail", Name: "send_reply"}, map[string]any{"to": "x"})
	m.refused = append(m.refused, err)
	return m.answer, nil
}

func recordedAnswer(t *testing.T) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "recorded-model-answer.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func cases() []learning.Case {
	one := func(run, who string) learning.Case {
		return learning.Case{
			Agent: "refund", Run: run, Sort: learning.SortKept,
			Input: json.RawMessage(`{"customer":"` + who + `"}`), Output: json.RawMessage(`{"reply":"old"}`),
		}
	}
	return []learning.Case{one("r1", "digest-ann"), one("r2", "digest-bob"), one("r3", "digest-cy")}
}

// @obligation PI-24 AC-101
// AC-101: shadow mode replays, sends no reply, keeps answers under their subject part and stops at the ceiling.
func TestAC101ShadowReplaysSendsNothingKeepsAnswersAndStopsAtCeiling(t *testing.T) {
	dir := t.TempDir()
	model := &recordedModel{answer: recordedAnswer(t)}
	s, err := shadow.Start(env(map[string]string{
		shadow.FlagSetting: "on", shadow.DirSetting: dir,
		shadow.CeilingSetting: "2",
	}), shadow.Flat{Runner: model, Cents: 1}, clock)
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.Run(context.Background(), "t1", "refund", replay.Candidate{}, cases())
	if err != nil {
		t.Fatal(err)
	}
	if !report.Stopped || report.Spent != 2 || len(report.Answers) != 2 || model.calls != 2 {
		t.Fatalf("the ceiling did not stop the pass: %+v, calls %d", report, model.calls)
	}
	checkNothingSent(t, model, report)
	checkErase(t, dir)
}

// checkErase proves subject erase reaches exactly the subject's shadow answer.
func checkErase(t *testing.T, dir string) {
	t.Helper()
	part := shadow.Part(dir)
	shown, err := part.Show(context.Background(), "t1", "customer", "digest-ann")
	if err != nil || len(shown) != 1 || part.Name() != shadow.PartName {
		t.Fatalf("the subject part does not show the answer: %v %v", shown, err)
	}
	removed, err := part.Erase(context.Background(), "t1", "customer", "digest-ann")
	if err != nil || removed != 1 {
		t.Fatalf("subject erase did not reach the shadow answer: %d %v", removed, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Fatalf("erase removed the wrong answers: %d left", len(left))
	}
}

// checkNothingSent proves every reply was refused and each answer is the recorded model answer.
func checkNothingSent(t *testing.T, model *recordedModel, report shadow.Report) {
	t.Helper()
	for _, refused := range model.refused {
		if !errors.Is(refused, replay.ErrNotRecorded) {
			t.Fatalf("a reply was not refused: %v", refused)
		}
	}
	if string(report.Answers[0].After) != string(model.answer) {
		t.Fatalf("the shadow answer is not the recorded model answer: %s", report.Answers[0].After)
	}
}

// @obligation PI-24 AC-102
// AC-102: with the flag at its default, shadow mode does not run.
func TestAC102ShadowFlagAtDefaultNeverRuns(t *testing.T) {
	model := &recordedModel{answer: recordedAnswer(t)}
	s, err := shadow.Start(env(map[string]string{shadow.DirSetting: t.TempDir()}), shadow.Flat{Runner: model}, clock)
	if !errors.Is(err, shadow.ErrOff) || s != nil {
		t.Fatalf("shadow mode started with its flag at default: %v", err)
	}
	if _, err := s.Run(context.Background(), "t1", "refund", replay.Candidate{}, cases()); !errors.Is(err, shadow.ErrOff) {
		t.Fatalf("an off shadow mode ran: %v", err)
	}
	if model.calls != 0 {
		t.Fatalf("the model was called %d times with shadow mode off", model.calls)
	}
}

func TestShadowSettingsFailClosed(t *testing.T) {
	if _, err := shadow.FromEnv(env(map[string]string{shadow.FlagSetting: "on"})); !errors.Is(err, shadow.ErrNoDir) {
		t.Fatalf("an on flag with no folder was taken: %v", err)
	}
	bad := map[string]string{shadow.FlagSetting: "on", shadow.DirSetting: "x", shadow.CeilingSetting: "-1"}
	if _, err := shadow.FromEnv(env(bad)); !errors.Is(err, shadow.ErrSetting) {
		t.Fatalf("a negative ceiling was taken: %v", err)
	}
	bad[shadow.CeilingSetting], bad[shadow.KeepSetting] = "5", "none"
	if _, err := shadow.FromEnv(env(bad)); !errors.Is(err, shadow.ErrSetting) {
		t.Fatalf("a word for keep days was taken: %v", err)
	}
}

func TestShadowPrunesAnswersPastKeepDays(t *testing.T) {
	dir := t.TempDir()
	old, fresh := filepath.Join(dir, "old.json"), filepath.Join(dir, "fresh.json")
	for _, path := range []string{old, fresh} {
		if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(old, fixed.AddDate(0, 0, -3), fixed.AddDate(0, 0, -3)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(fresh, fixed, fixed); err != nil {
		t.Fatal(err)
	}
	_, err := shadow.Start(env(map[string]string{
		shadow.FlagSetting: "on", shadow.DirSetting: dir,
		shadow.KeepSetting: "2",
	}), shadow.Flat{}, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an answer past its keep days stayed: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("a fresh answer was pruned: %v", err)
	}
}

func TestShadowStopsOnAFailedRun(t *testing.T) {
	failing := shadow.Flat{Runner: failRunner{}, Cents: 1}
	s, err := shadow.Start(env(map[string]string{shadow.FlagSetting: "on", shadow.DirSetting: t.TempDir()}),
		failing, clock)
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.Run(context.Background(), "t1", "refund", replay.Candidate{}, cases())
	if err == nil || report.Spent != 1 || len(report.Answers) != 0 {
		t.Fatalf("a failed run did not stop the pass: %+v %v", report, err)
	}
	bad := cases()[:1]
	bad[0].Answers = json.RawMessage(`{`)
	if _, err := s.Run(context.Background(), "t1", "refund", replay.Candidate{}, bad); err == nil {
		t.Fatal("unreadable recorded answers were taken")
	}
}

type failRunner struct{}

func (failRunner) Run(context.Context, replay.Trial) (json.RawMessage, error) {
	return nil, errors.New("the engine stopped")
}
