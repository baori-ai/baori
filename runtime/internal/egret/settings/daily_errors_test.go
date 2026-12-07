package settings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// dailyOver is a Daily in dir over an applied store holding one version with the given values.
func dailyOver(t *testing.T, dir string, values ...map[string]any) *Daily {
	t.Helper()
	applied := &Store{}
	held := version(t, 1, values...)
	if err := applied.Put(held); err != nil {
		t.Fatal(err)
	}
	return &Daily{Environment: held.Environment, Applied: applied, Dir: dir}
}

// perDay is a runs.max_per_day value.
func perDay(value any) map[string]any {
	return map[string]any{fieldKey: KeyRunsPerDay, fieldType: typeInteger, fieldValue: value}
}

// @obligation AC-13
// TestAC13TheFoldersComeFromTheirOwnSettings proves the connector's folder is BAORI_CONNECTOR_DIR, else the folder of
// BAORI_CONNECTOR_STATE, else none, and the applied folder is BAORI_APPLIED_DIR, else the connector's folder.
func TestAC13TheFoldersComeFromTheirOwnSettings(t *testing.T) {
	envOf := func(values map[string]string) func(string) string { return func(k string) string { return values[k] } }
	both := envOf(map[string]string{ConnectorDirSetting: "/c", ConnectorStateSetting: "/s/f"})
	failIf(t, ConnectorDir(both) != "/c", "want BAORI_CONNECTOR_DIR first")
	failIf(t, ConnectorDir(envOf(map[string]string{ConnectorStateSetting: "/s/state.json"})) != "/s",
		"want the state file's folder")
	failIf(t, ConnectorDir(envOf(nil)) != "", "want no folder")
	failIf(t, AppliedDir(envOf(map[string]string{AppliedDirSetting: "/a"}), "/c") != "/a", "want BAORI_APPLIED_DIR")
	failIf(t, AppliedDir(envOf(nil), "/c") != "/c", "want the connector's folder")
}

// @obligation AC-13
// TestAC13ARunPastTheMostInMemoryIsRefusedWithThePlainNextStep proves a Daily with no folder and the system clock
// counts in memory and refuses the run past the most with runs-per-day-reached and the plain next step.
func TestAC13ARunPastTheMostInMemoryIsRefusedWithThePlainNextStep(t *testing.T) {
	daily := dailyOver(t, "", perDay(1))
	token, err := daily.AdmitPlan(codePlan())
	failIf(t, err != nil || token.Agent != agentRefund, "got %+v %v, want the first run counted", token, err)
	_, err = daily.AdmitPlan(codePlan())
	var refusal *DailyRefusal
	failIf(t, !errors.Is(err, ErrRunsPerDay) || !errors.As(err, &refusal) || refusal.Code != CodeRunsPerDay ||
		!strings.Contains(err.Error(), "its 1 runs for today") || !strings.Contains(err.Error(), "midnight UTC"),
		"got %v, want runs-per-day-reached with the next step", err)
	got, err := daily.Count(agentRefund, time.Now())
	failIf(t, err != nil || got != 1, "got %d %v, want one run counted today", got, err)
}

// @obligation AC-13
// TestAC13AnAgentWithNoVersionOrNoPlanIsAdmittedUncounted proves an agent with no applied version, no plan and no
// Daily each admit the run with the zero token.
func TestAC13AnAgentWithNoVersionOrNoPlanIsAdmittedUncounted(t *testing.T) {
	daily := dailyOver(t, "", perDay(1))
	other := codePlan()
	other.Agent = agentOther
	for _, admit := range []func() (DailyToken, error){
		func() (DailyToken, error) { return daily.AdmitPlan(other) },
		func() (DailyToken, error) { return daily.AdmitPlan(nil) },
		func() (DailyToken, error) { return (*Daily)(nil).AdmitPlan(codePlan()) },
	} {
		token, err := admit()
		failIf(t, err != nil || token != (DailyToken{}), "got %+v %v, want an uncounted admit", token, err)
	}
}

// @obligation AC-13
// TestAC13AnAppliedVersionThatDoesNotReadRefusesTheRun proves a store that does not read, a version that does not
// read and a most per day that is not a number each refuse the run rather than let it past its most.
func TestAC13AnAppliedVersionThatDoesNotReadRefusesTheRun(t *testing.T) {
	broken := t.TempDir()
	must(t, os.WriteFile(filepath.Join(broken, AppliedFile), []byte("not json"), 0o600))
	unreadable := &Daily{Environment: envProd, Applied: &Store{Dir: broken}}
	notJSON := dailyOver(t, "")
	must(t, notJSON.Applied.Put(Applied{Agent: agentRefund, Environment: envProd, Payload: []byte("{")}))
	for name, daily := range map[string]*Daily{
		"cannot be read": unreadable, "does not read": notJSON, "does not read: ": dailyOver(t, "", perDay("many")),
	} {
		_, err := daily.AdmitPlan(codePlan())
		failIf(t, err == nil || !strings.Contains(err.Error(), name), "got %v, want the version %s", err, name)
	}
}

// @obligation AC-91
// TestAC91ACountFileOrLockThatCannotBeReadRefusesTheRunAndTheGiveBack proves a folder the lock cannot be opened in
// and a count file that does not read, or is a folder, each refuse the run and fail a give back.
func TestAC91ACountFileOrLockThatCannotBeReadRefusesTheRunAndTheGiveBack(t *testing.T) {
	token := DailyToken{Agent: agentRefund, Day: "2026-12-07"}
	missing := filepath.Join(t.TempDir(), "gone")
	notJSON, isFolder := t.TempDir(), t.TempDir()
	must(t, os.WriteFile(filepath.Join(notJSON, DailyFile), []byte("not json"), 0o600))
	must(t, os.Mkdir(filepath.Join(isFolder, DailyFile), 0o700))
	for dir, want := range map[string]string{
		missing: "cannot be read, so", notJSON: "count cannot be read:", isFolder: "count cannot be read:",
	} {
		_, err := dailyOver(t, dir, perDay(5)).AdmitPlan(codePlan())
		failIf(t, err == nil || !strings.Contains(err.Error(), want), "%s: got %v, want the run refused", dir, err)
		err = dailyOver(t, dir, perDay(5)).GiveBack(token)
		failIf(t, err == nil || !strings.Contains(err.Error(), want), "%s: got %v, want no give back", dir, err)
	}
}

// @obligation AC-91
// TestAC91ACountThatCannotBeWrittenRefusesTheRunAndCountsNothing proves a folder the count cannot be written to
// refuses the run and leaves the day's count as it was.
func TestAC91ACountThatCannotBeWrittenRefusesTheRunAndCountsNothing(t *testing.T) {
	locked := t.TempDir()
	must(t, os.WriteFile(lockPath(locked), nil, 0o600))
	must(t, os.Chmod(locked, 0o500))                  //nolint:gosec // a read-only test folder
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // give the folder back for cleanup
	daily := dailyOver(t, locked, perDay(5))
	_, err := daily.AdmitPlan(codePlan())
	failIf(t, err == nil || !strings.Contains(err.Error(), "cannot be kept"), "got %v, want the run refused", err)
	got, err := daily.Count(agentRefund, time.Now())
	failIf(t, err != nil || got != 0, "got %d %v, want nothing counted", got, err)
}
