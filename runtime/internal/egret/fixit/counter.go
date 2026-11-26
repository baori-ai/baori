// Package fixit keeps the failed-try count of each non-production environment (AF-D95): the consecutive failed
// staging tries, counted when a build, a start or the checks run when live fail, reset when the environment goes
// live, and kept across restarts. It serves the count, and the count alone, on
// GET /_baori/v1/environments/{environment}/fix-it behind the per-caller limiter, so the local MCP tool can refuse a
// fourth try from the server's count. It holds no name, address or message, only environment names and numbers.
package fixit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The layout on the state volume: fixit/tries.json, replaced whole and atomically.
const (
	folderName = "fixit"
	fileName   = "tries.json"
	folderMode = 0o700
	fileMode   = 0o600
)

// maxTries caps a count so a stuck environment never overflows a number a page or a contract reads.
const maxTries = 1_000_000

// maxRows is the most environments observed state lists (the contract's own limit).
const maxRows = 51

var environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ErrEnvironment marks an environment name that is not a name a policy can hold.
var ErrEnvironment = errors.New(
	"fixit: that is not an environment name; use lower-case letters, digits and hyphens, up to 64 characters")

// Counter is the seams.TryCounter kept on the state volume.
type Counter struct {
	path string
	mu   sync.Mutex
}

var _ seams.TryCounter = (*Counter)(nil)

// Open opens the counter under the connector's state folder, creating its folder, and refuses with an error that
// says the fix when the folder cannot be written or the file does not read.
func Open(stateDir string) (*Counter, error) {
	dir := filepath.Join(stateDir, folderName)
	if err := os.MkdirAll(dir, folderMode); err != nil {
		return nil, fmt.Errorf("the fix-it folder %s is not writable (%w); give the connector's user write access "+
			"to BAORI_CONNECTOR_DIR and start it again", dir, err)
	}
	c := &Counter{path: filepath.Join(dir, fileName)}
	if _, err := c.load(); err != nil {
		return nil, err
	}
	return c, nil
}

// Failed counts one more failed try of an environment and gives the new count.
func (c *Counter) Failed(_ context.Context, environment string) (int, error) {
	if !environmentPattern.MatchString(environment) {
		return 0, ErrEnvironment
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	counts, err := c.load()
	if err != nil {
		return 0, err
	}
	counts[environment] = min(counts[environment]+1, maxTries)
	if err := c.store(counts); err != nil {
		return 0, err
	}
	return counts[environment], nil
}

// Live resets the count of an environment to 0: it went live.
func (c *Counter) Live(_ context.Context, environment string) error {
	if !environmentPattern.MatchString(environment) {
		return ErrEnvironment
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	counts, err := c.load()
	if err != nil {
		return err
	}
	if _, ok := counts[environment]; !ok {
		return nil
	}
	delete(counts, environment)
	return c.store(counts)
}

// Count is the count of an environment, 0 when it has none or is not a name.
func (c *Counter) Count(_ context.Context, environment string) (int, error) {
	if !environmentPattern.MatchString(environment) {
		return 0, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	counts, err := c.load()
	if err != nil {
		return 0, err
	}
	return counts[environment], nil
}

// Record counts what a desired upload came to for an environment: a failed run counts one failed try, going live
// resets the count, and anything else, a refusal before the run included, leaves it as it is. Production keeps no
// count, so a production environment is ignored.
func (c *Counter) Record(ctx context.Context, environment string, production bool, outcome seams.Outcome) error {
	if production {
		return nil
	}
	if outcome.Stage == seams.StageFailed {
		_, err := c.Failed(ctx, environment)
		return err
	}
	if outcome.Stage == seams.StageLive {
		return c.Live(ctx, environment)
	}
	return nil
}

// Rows is the fix_it block of observed state: one row for every environment with failed tries, by name. It is nil
// when none has any, and a counter that cannot read its file reports none rather than a made-up number.
func (c *Counter) Rows(_ context.Context) []egret.ObservedFixIt {
	c.mu.Lock()
	defer c.mu.Unlock()
	counts, err := c.load()
	if err != nil || len(counts) == 0 {
		return nil
	}
	names := slices.Sorted(maps.Keys(counts))
	rows := make([]egret.ObservedFixIt, 0, len(names))
	for _, name := range names[:min(len(names), maxRows)] {
		rows = append(rows, egret.ObservedFixIt{Environment: name, FailedTries: counts[name]})
	}
	return rows
}

func (c *Counter) load() (map[string]int, error) {
	raw, err := os.ReadFile(c.path) //nolint:gosec // the counter's own file under the state folder
	if errors.Is(err, os.ErrNotExist) {
		return map[string]int{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the fix-it counts: %w", err)
	}
	counts := map[string]int{}
	if err := json.Unmarshal(raw, &counts); err != nil {
		return nil, fmt.Errorf("the fix-it counts file %s does not read; delete it to start the counts again: %w",
			c.path, err)
	}
	for name, count := range counts {
		if !environmentPattern.MatchString(name) || count < 0 || count > maxTries {
			return nil, fmt.Errorf("the fix-it counts file %s holds a value that is not a count; delete it to start "+
				"the counts again", c.path)
		}
	}
	return counts, nil
}

// store replaces the file whole: the bytes go to a synced temporary file (mode 0600, as CreateTemp makes it) that
// is then renamed over it, so a crash never leaves part of a count.
func (c *Counter) store(counts map[string]int) error {
	raw, _ := json.Marshal(counts) // a map of names to numbers always encodes
	temp, err := os.CreateTemp(filepath.Dir(c.path), ".tries-*")
	if err != nil {
		return fmt.Errorf("writing the fix-it counts: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, written := temp.Write(raw)
	if err := errors.Join(written, temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("writing the fix-it counts: %w", err)
	}
	if err := os.Rename(temp.Name(), c.path); err != nil {
		return fmt.Errorf("writing the fix-it counts: %w", err)
	}
	return nil
}
