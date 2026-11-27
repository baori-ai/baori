package shadow_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/shadow"
)

// TestShadowStartFailsClosedOnABadSettingOrFolder starts nothing with a bad setting, a folder that cannot be made or
// a folder that cannot be opened to prune.
func TestShadowStartFailsClosedOnABadSettingOrFolder(t *testing.T) {
	model := shadow.Flat{Runner: &recordedModel{answer: recordedAnswer(t)}}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	folders := map[string][2]string{
		"bad setting": {t.TempDir(), "none"}, "under a file": {filepath.Join(file, "x"), "1"}, "locked": {locked, "1"},
	}
	for name, folder := range folders {
		settings := map[string]string{shadow.FlagSetting: "on", shadow.DirSetting: folder[0], shadow.KeepSetting: folder[1]}
		if _, err := shadow.Start(env(settings), model, clock); err == nil {
			t.Errorf("%s: shadow mode started", name)
		}
	}
}

// TestShadowStopsWhenAnAnswerCannotBeKept stops the pass when an answer cannot be written or its folder is gone.
func TestShadowStopsWhenAnAnswerCannotBeKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "answers")
	s, err := shadow.Start(env(map[string]string{shadow.FlagSetting: "on", shadow.DirSetting: dir}),
		shadow.Flat{Runner: &recordedModel{answer: recordedAnswer(t)}}, clock)
	if err != nil {
		t.Fatal(err)
	}
	bad := cases()[:1]
	bad[0].Input = json.RawMessage(`{`)
	if report, err := s.Run(context.Background(), "t1", "refund", replay.Candidate{}, bad); err == nil ||
		len(report.Answers) != 0 {
		t.Fatalf("an answer that cannot be written was kept: %+v", report)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if report, err := s.Run(context.Background(), "t1", "refund", replay.Candidate{}, cases()); err == nil ||
		len(report.Answers) != 0 {
		t.Fatalf("an answer was kept with its folder gone: %+v", report)
	}
}
