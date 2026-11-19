package secrets_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/secrets"
)

const (
	modelKey = "MODEL_API_KEY"
	planted  = "planted-secret-value"
	rotated  = "rotated-secret-value"
)

// clock is a time the test moves.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func start() *clock { return &clock{at: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)} }

func write(t *testing.T, dir, name, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func env(values map[string]string) secrets.Env {
	return func(name string) string { return values[name] }
}

func reader(c *clock, logs *bytes.Buffer, sources ...secrets.Source) *secrets.Reader {
	return secrets.New(c.now, slog.New(slog.NewJSONHandler(logs, nil)), sources...)
}

func TestAC35ARotatedFileValueIsUsedAfterFiveMinutesAndTheCachedOneBefore(t *testing.T) {
	dir, c, logs := t.TempDir(), start(), &bytes.Buffer{}
	write(t, dir, modelKey, planted)
	r := reader(c, logs, secrets.Dir(dir))
	if got, err := r.Get(modelKey); got != planted || err != nil {
		t.Fatalf("the first read gave %q %v", got, err)
	}
	write(t, dir, modelKey, rotated)
	c.pass(secrets.Cache - time.Second)
	if got := r.Env(modelKey); got != planted {
		t.Errorf("before 5 minutes the read gave %q", got)
	}
	c.pass(time.Second)
	if got := r.Env(modelKey); got != rotated {
		t.Errorf("after 5 minutes the read gave %q", got)
	}
}

func TestAC36ANameInNoSourceFailsNamingTheSecretAndNoValue(t *testing.T) {
	dir := t.TempDir()
	r := reader(start(), &bytes.Buffer{}, secrets.Dir(dir), env(map[string]string{"OTHER": planted}))
	_, err := r.Get(modelKey)
	if !errors.Is(err, secrets.ErrMissing) || !strings.Contains(err.Error(), modelKey) ||
		!strings.Contains(err.Error(), "the environment variable "+modelKey) || strings.Contains(err.Error(), planted) {
		t.Errorf("a missing secret gave %v", err)
	}
}

func TestAC37TheFileWinsOverTheEnvironmentAndTheEnvironmentAnswersWithNoFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, modelKey, planted)
	r := reader(start(), &bytes.Buffer{}, secrets.Dir(dir), env(map[string]string{modelKey: rotated, "B": rotated}))
	if got := r.Env(modelKey); got != planted {
		t.Errorf("with both the read gave %q", got)
	}
	if got := r.Env("B"); got != rotated {
		t.Errorf("with no file the read gave %q", got)
	}
}

func TestAC38ANameHoldingAPathIsRefusedAndNoFileOutsideTheFolderOpens(t *testing.T) {
	outer := t.TempDir()
	dir := filepath.Join(outer, "secrets")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, outer, "x", planted)
	r := reader(start(), &bytes.Buffer{}, secrets.Dir(dir))
	for _, name := range []string{"../x", "a/b", filepath.Join(outer, "x"), "", "x.y"} {
		got, err := r.Get(name)
		if !errors.Is(err, secrets.ErrName) || got != "" || strings.Contains(err.Error(), planted) {
			t.Errorf("the name %q gave %q %v", name, got, err)
		}
	}
}

// counted is a source that counts its reads.
type counted struct {
	reads atomic.Int64
}

func (c *counted) Where(name string) string { return "the counted source of " + name }

func (c *counted) Read(string) (string, bool, error) {
	c.reads.Add(1)
	return planted, true, nil
}

func TestAC39ManyCallersAtTheExpiryInstantReadTheSourceOnce(t *testing.T) {
	c, source := start(), &counted{}
	r := reader(c, &bytes.Buffer{}, source)
	r.Env(modelKey)
	c.pass(secrets.Cache)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { r.Env(modelKey) })
	}
	wg.Wait()
	if got := source.reads.Load(); got != 2 {
		t.Errorf("the source was read %d times, want once at start and once at the expiry", got)
	}
}

func TestAC42ARemovedFileKeepsItsLastValueOneMorePeriodLoggedThenIsRefused(t *testing.T) {
	dir, c, logs := t.TempDir(), start(), &bytes.Buffer{}
	write(t, dir, modelKey, planted)
	r := reader(c, logs, secrets.Dir(dir))
	r.Env(modelKey)
	if err := os.Remove(filepath.Join(dir, modelKey)); err != nil {
		t.Fatal(err)
	}
	c.pass(secrets.Cache)
	for range 2 {
		if got, err := r.Get(modelKey); got != planted || err != nil {
			t.Fatalf("in the extra period the read gave %q %v", got, err)
		}
	}
	if failed := strings.Count(logs.String(), "a secret read failed"); failed != 2 {
		t.Errorf("%d failed reads were logged, want 2: %s", failed, logs)
	}
	c.pass(secrets.Cache)
	_, err := r.Get(modelKey)
	if !errors.Is(err, secrets.ErrGone) || !strings.Contains(err.Error(), modelKey) ||
		strings.Contains(err.Error(), planted) {
		t.Errorf("after the extra period the read gave %v", err)
	}
	if strings.Contains(logs.String(), planted) {
		t.Errorf("a value reached the log: %s", logs)
	}
}

func TestAC43AnEmptyOrUnreadableFileFailsAndNeverFallsBackToTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "EMPTY", "  ")
	if err := os.Mkdir(filepath.Join(dir, "FOLDER"), 0o700); err != nil {
		t.Fatal(err)
	}
	r := reader(start(), &bytes.Buffer{}, secrets.Dir(dir), env(map[string]string{"EMPTY": planted, "FOLDER": planted}))
	for _, name := range []string{"EMPTY", "FOLDER"} {
		got, err := r.Get(name)
		if err == nil || got != "" || !strings.Contains(err.Error(), filepath.Join(dir, name)) {
			t.Errorf("%s gave %q %v", name, got, err)
		}
	}
}

func TestAC47EveryReadAndEveryChangeIsAuditedByNameAndTimeWithNoValue(t *testing.T) {
	dir, c, logs := t.TempDir(), start(), &bytes.Buffer{}
	write(t, dir, modelKey, planted)
	r := reader(c, logs, secrets.Dir(dir))
	r.Env(modelKey)
	write(t, dir, modelKey, rotated)
	c.pass(secrets.Cache)
	r.Env(modelKey)
	audit := logs.String()
	if strings.Count(audit, `"msg":"a secret was read"`) != 2 || strings.Count(audit, `"msg":"a secret changed"`) != 1 ||
		strings.Count(audit, `"name":"`+modelKey+`"`) != 3 || strings.Count(audit, `"at":"2026-11-19T09:0`) != 3 {
		t.Errorf("the audit is %s", audit)
	}
	if strings.Contains(audit, planted) || strings.Contains(audit, rotated) {
		t.Errorf("a value reached the audit: %s", audit)
	}
}

func TestAC35AThingBuiltFromASecretIsBuiltAgainOnlyOnceItsValueChanged(t *testing.T) {
	value, builds := planted, 0
	rebuilt, err := secrets.NewRebuilt(func() string { return value }, func(key string) (string, error) {
		builds++
		if key == "broken" {
			return "", errors.New("refused")
		}
		return "client of " + key, nil
	})
	if err != nil || rebuilt.Current() != "client of "+planted || builds != 1 {
		t.Fatalf("the first build gave %v after %d builds", err, builds)
	}
	value = rotated
	if got := rebuilt.Current(); got != "client of "+rotated || builds != 2 {
		t.Errorf("after a rotation it gave %q after %d builds", got, builds)
	}
	for _, kept := range []string{"", "broken"} {
		value = kept
		if got := rebuilt.Current(); got != "client of "+rotated {
			t.Errorf("a secret of %q gave %q", kept, got)
		}
	}
}
