package main

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/unblockwire"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/shadow"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// @obligation AC-74 PI-16
// TestAC74GuardServePassesTheLicenceFolderToTheLicenceCheck: guard serve takes --licences and the licence check reads
// that folder as BAORI_LICENCE_DIR; with no flag the setting is read as it is.
func TestAC74GuardServePassesTheLicenceFolderToTheLicenceCheck(t *testing.T) {
	options, err := parseServe([]string{"--licences", "/srv/baori/licences"})
	if err != nil {
		t.Fatal(err)
	}
	env := unblockwire.WithLicences(func(name string) string { return "from-settings-" + name }, options.Licences)
	if got := licence.FolderFrom(env).Dir; got != "/srv/baori/licences" {
		t.Fatalf("the licence check reads %q, want the --licences folder", got)
	}
	plain := unblockwire.WithLicences(func(string) string { return "/from/settings" }, "")
	if got := licence.FolderFrom(plain).Dir; got != "/from/settings" {
		t.Fatalf("with no flag the licence check reads %q", got)
	}
}

// @obligation AC-69 AC-70 PI-15
// TestAC69TheGuardRegistersItsServerStoresWithTheSubjectErase: the stores the guard wiring registers reach a subject
// erase with no command change: the run log file naming the person is removed and another person's stays.
func TestAC69TheGuardRegistersItsServerStoresWithTheSubjectErase(t *testing.T) {
	logs := t.TempDir()
	for name, body := range map[string]string{"a.json": `{"subject":"sha256:c42digest"}`, "b.json": `{"customer":"c-7"}`} {
		if err := os.WriteFile(filepath.Join(logs, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings := map[string]string{"BAORI_RUN_LOG_DIR": logs, "BAORI_BACKUP_HOLD_DAYS": "35"}
	named := phasehwire.RegisterServerStores(func(name string) string { return settings[name] })
	t.Cleanup(func() { subjects.Unregister(phasehwire.RunLogsPart) })
	var part hooks.SubjectPart
	for _, one := range subjects.Registered() {
		if one.Name() == phasehwire.RunLogsPart {
			part = one
		}
	}
	if !slices.Equal(named, []string{phasehwire.RunLogsPart}) || part == nil {
		t.Fatalf("the guard registered %v", named)
	}
	if removed, err := part.Erase(context.Background(), "default", "customer", "sha256:c42digest"); removed != 1 ||
		err != nil {
		t.Fatalf("the run logs erased %d: %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(logs, "b.json")); err != nil {
		t.Fatalf("another person's run log went: %v", err)
	}
}

// @obligation AC-39 PI-08
// TestAC39ADevGuardServesTheSavedStepTestResultsToTheView: the wired dev guard answers GET /api/step-tests from
// .baori/step-tests.json beside the plans, so the draft view lights up; a guard without --dev does not serve it.
func TestAC39ADevGuardServesTheSavedStepTestResultsToTheView(t *testing.T) {
	baori := t.TempDir()
	saved := `{"results":[{"step":"ask","passed":1,"failed":0}]}`
	if err := os.WriteFile(filepath.Join(baori, "step-tests.json"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dev := range []bool{true, false} {
		opts := options(t)
		if err := os.CopyFS(filepath.Join(baori, "plans"), os.DirFS(opts.Plans)); err != nil && dev {
			t.Fatal(err)
		}
		opts.Plans, opts.Dev = filepath.Join(baori, "plans"), dev
		e, api, err := wire(context.Background(), serving{options: opts, logger: slog.New(slog.DiscardHandler)})
		if err != nil {
			t.Fatalf("wire: %v", err)
		}
		web := httptest.NewServer(api.Handler())
		got := get(context.Background(), t, web.URL+"/api/step-tests")
		web.Close()
		e.Close()
		if served := strings.Contains(got, `"step":"ask"`); served != dev {
			t.Fatalf("dev %v: the guard answered %s", dev, got)
		}
	}
}

// @obligation AC-101 PI-24
// TestAC101TheGuardRegistersShadowAnswersWithTheSubjectErase: with BAORI_SHADOW_DIR set, even with shadow mode off,
// the guard registers the shadow answers as a subject erase part, so answers kept earlier stay erasable.
func TestAC101TheGuardRegistersShadowAnswersWithTheSubjectErase(t *testing.T) {
	settings := map[string]string{shadow.DirSetting: t.TempDir()}
	named := phasehwire.RegisterServerStores(func(name string) string { return settings[name] })
	t.Cleanup(func() { subjects.Unregister(shadow.PartName) })
	found := slices.ContainsFunc(subjects.Registered(), func(one hooks.SubjectPart) bool {
		return one.Name() == shadow.PartName
	})
	if !slices.Equal(named, []string{shadow.PartName}) || !found {
		t.Fatalf("the guard registered %v", named)
	}
}
