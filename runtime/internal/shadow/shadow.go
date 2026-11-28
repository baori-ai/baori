// Package shadow is shadow mode (I29, FR-66): one capability every agent shares. It replays a candidate change
// against recorded runs on the customer's own server through the replay engine, with each run's recorded tool
// answers as the only tool caller, so no live tool is called and no reply reaches a customer. Each shadow answer is
// kept as a file under its own subject part, so subject erase reaches it, and is pruned after its keep days. Shadow
// mode is off unless its flag is on, and it stops at its spend ceiling.
package shadow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// The settings shadow mode reads, and the name its answers carry on subject show, erase and the receipt.
const (
	FlagSetting    = "BAORI_SHADOW"
	CeilingSetting = "BAORI_SHADOW_CEILING_CENTS"
	DirSetting     = "BAORI_SHADOW_DIR"
	KeepSetting    = "BAORI_SHADOW_KEEP_DAYS"
	PartName       = "shadow answers"
	// DefaultCeilingCents is the spend ceiling when the flag is on and no ceiling is set.
	DefaultCeilingCents = 100
	// DefaultKeepDays is how long a shadow answer is kept when no keep days are set.
	DefaultKeepDays = 30
)

// The errors of shadow mode.
var (
	ErrOff     = errors.New("shadow mode is off; set BAORI_SHADOW=on to turn it on")
	ErrNoDir   = errors.New("shadow mode is on but BAORI_SHADOW_DIR is not set; set it to a folder for shadow answers")
	ErrSetting = errors.New("a shadow mode setting is not a whole number above zero; fix it and start again")
)

// Config is shadow mode's settings.
type Config struct {
	On           bool
	CeilingCents int64
	Dir          string
	KeepDays     int
}

// FromEnv reads the settings. The flag is off unless it says "on"; an on flag needs a folder.
func FromEnv(env func(string) string) (Config, error) {
	c := Config{
		On: env(FlagSetting) == "on", Dir: env(DirSetting), CeilingCents: DefaultCeilingCents,
		KeepDays: DefaultKeepDays,
	}
	if !c.On {
		return c, nil
	}
	if c.Dir == "" {
		return c, ErrNoDir
	}
	var err error
	if c.CeilingCents, err = number(env(CeilingSetting), DefaultCeilingCents); err != nil {
		return c, err
	}
	keep, err := number(env(KeepSetting), DefaultKeepDays)
	c.KeepDays = int(keep)
	return c, err
}

func number(raw string, fallback int64) (int64, error) {
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w: %q", ErrSetting, raw)
	}
	return n, nil
}

// Runner runs one trial and says what it cost in cents.
type Runner interface {
	Run(ctx context.Context, t replay.Trial) (json.RawMessage, int64, error)
}

// Flat prices every trial of a replay runner, such as replay.EngineRunner, at the same cents.
type Flat struct {
	Runner replay.Runner
	Cents  int64
}

// Run runs the trial and gives its flat price.
func (f Flat) Run(ctx context.Context, t replay.Trial) (json.RawMessage, int64, error) {
	out, err := f.Runner.Run(ctx, t)
	return out, f.Cents, err
}

// Shadow is shadow mode turned on.
type Shadow struct {
	config Config
	runner Runner
	now    func() time.Time
}

// Start gives shadow mode when its flag is on, after pruning answers past their keep days. With the flag off it
// gives ErrOff and nothing runs.
func Start(env func(string) string, runner Runner, now func() time.Time) (*Shadow, error) {
	c, err := FromEnv(env)
	if err != nil {
		return nil, err
	}
	if !c.On {
		return nil, ErrOff
	}
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("making the shadow answers folder: %w", err)
	}
	s := &Shadow{config: c, runner: runner, now: now}
	return s, s.Prune()
}

// Report is what one shadow pass did: the answers it kept, what it spent and whether the ceiling stopped it.
type Report struct {
	Answers []learning.CaseResult
	Spent   int64
	Stopped bool
}

// answer is one kept shadow answer, as written under the part's folder.
type answer struct {
	Tenant string          `json:"tenant"`
	Agent  string          `json:"agent"`
	Run    string          `json:"run"`
	Input  json.RawMessage `json:"input,omitempty"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after"`
	At     time.Time       `json:"at"`
}

// Run replays the candidate against the recorded cases until the spend ceiling is reached, and keeps each answer.
// It sends nothing: every tool call is answered from the case's records or refused.
func (s *Shadow) Run(ctx context.Context, tenant, agent string, c replay.Candidate, cases []learning.Case) (
	Report, error,
) {
	var report Report
	if s == nil {
		return report, ErrOff
	}
	for _, one := range cases {
		if report.Spent >= s.config.CeilingCents {
			report.Stopped = true
			break
		}
		tools, err := replay.NewRecorded(one.Answers)
		if err != nil {
			return report, err
		}
		out, cost, err := s.runner.Run(ctx, replay.Trial{
			Tenant: tenant, Agent: agent, Case: one, Tools: tools,
			Candidate: c,
		})
		report.Spent += cost
		if err != nil {
			return report, fmt.Errorf("shadow run of %s stopped: %w", one.Run, err)
		}
		kept := answer{tenant, agent, one.Run, one.Input, one.Output, out, s.now().UTC()}
		if err := s.keep(kept); err != nil {
			return report, err
		}
		report.Answers = append(report.Answers, learning.CaseResult{Run: one.Run, Before: one.Output, After: out})
	}
	return report, nil
}

func (s *Shadow) keep(a answer) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("writing a shadow answer: %w", err)
	}
	sum := sha256.Sum256([]byte(a.Tenant + "\x00" + a.Agent + "\x00" + a.Run))
	path := filepath.Join(s.config.Dir, hex.EncodeToString(sum[:16])+".json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("keeping a shadow answer: %w", err)
	}
	return nil
}

// Prune removes the shadow answers older than the keep days. Answers sit flat in the folder, and removal stays
// inside it.
func (s *Shadow) Prune() error {
	cutoff := s.now().AddDate(0, 0, -s.config.KeepDays)
	root, err := os.OpenRoot(s.config.Dir)
	if err != nil {
		return fmt.Errorf("opening the shadow answers folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("reading the shadow answers folder: %w", err)
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !entry.Type().IsRegular() || !info.ModTime().Before(cutoff) {
			continue
		}
		if err := root.Remove(entry.Name()); err != nil {
			return fmt.Errorf("pruning a shadow answer: %w", err)
		}
	}
	return nil
}

// Part is the shadow answers under dir as a place a person's data lives, for subject show and erase.
func Part(dir string) subjects.FilesPart {
	return subjects.FilesPart{PartName: PartName, Dir: dir}
}
