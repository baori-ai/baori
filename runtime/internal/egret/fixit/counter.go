// Package fixit keeps the failed-try count of each non-production environment (AF-D95): the consecutive failed
// staging tries, counted when a build, a start or the checks run when live fail, reset when the environment goes
// live, and kept across restarts. It serves the count, and the count alone, on
// GET /_baori/v1/environments/{environment}/fix-it behind the per-caller limiter, so the local MCP tool can refuse a
// fourth try from the server's count. A try the trust policy refused (action-off-list, release-outside-policy) is not
// counted: it marks the environment waiting on a person, which the route answers beside the count, until the
// environment goes live again or a newly signed trust policy names it. It holds no name, address or message, only
// environment names and numbers.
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

// The layout on the state volume: fixit/tries.json and fixit/waiting.json, each replaced whole and atomically.
const (
	folderName  = "fixit"
	fileName    = "tries.json"
	waitingName = "waiting.json"
	folderMode  = 0o700
	fileMode    = 0o600
)

// maxTries caps a count so a stuck environment never overflows a number a page or a contract reads.
const maxTries = 1_000_000

// maxRows is the most environments observed state lists (the contract's own limit).
const maxRows = 51

var environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// codeOutsidePolicy is the gate's refusal of a release the trust policy does not allow (gate.CodeOutsidePolicy).
const codeOutsidePolicy = "release-outside-policy"

// NeedsPerson reports whether a refusal is the trust policy's own: an action off its list or a release outside it.
// Trying again cannot fix it, so it is not a failed try; a person has to change the policy or the release.
func NeedsPerson(code string) bool {
	return code == egret.CodeActionOffList || code == codeOutsidePolicy
}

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

// Live resets the count of an environment to 0 and ends its wait on a person: it went live.
func (c *Counter) Live(_ context.Context, environment string) error {
	if !environmentPattern.MatchString(environment) {
		return ErrEnvironment
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.setWaiting(environment, false); err != nil {
		return err
	}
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

// WaitOnPerson marks an environment waiting on a person: the trust policy refused its try. The count is left as it
// is; the mark stays until the environment goes live or a newly signed trust policy names it.
func (c *Counter) WaitOnPerson(_ context.Context, environment string) error {
	if !environmentPattern.MatchString(environment) {
		return ErrEnvironment
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setWaiting(environment, true)
}

// PolicySigned ends the wait on a person of each environment a newly signed trust policy names: the person acted on
// the policy that refused the try, so the fix loop may go on. The count is left as it is.
func (c *Counter) PolicySigned(_ context.Context, environments []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, environment := range environments {
		if !environmentPattern.MatchString(environment) {
			continue
		}
		if err := c.setWaiting(environment, false); err != nil {
			return err
		}
	}
	return nil
}

// WaitingOnPerson reports whether an environment waits on a person, false when it does not or is not a name.
func (c *Counter) WaitingOnPerson(_ context.Context, environment string) (bool, error) {
	if !environmentPattern.MatchString(environment) {
		return false, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	waiting, err := c.loadWaiting()
	if err != nil {
		return false, err
	}
	return slices.Contains(waiting, environment), nil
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

// Record counts what a desired upload came to for an environment: a failed run counts one failed try, a run the
// trust policy refused waits on a person instead, going live resets the count, and anything else, a refusal before
// the run included, leaves it as it is. Production keeps no count, so a production environment is ignored.
func (c *Counter) Record(ctx context.Context, environment string, production bool, outcome seams.Outcome) error {
	if production {
		return nil
	}
	if outcome.Stage == seams.StageFailed && NeedsPerson(outcome.Code) {
		return c.WaitOnPerson(ctx, environment)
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

// loadWaiting reads the environments waiting on a person, none when the file does not exist yet.
func (c *Counter) loadWaiting() ([]string, error) {
	path := filepath.Join(filepath.Dir(c.path), waitingName)
	raw, err := os.ReadFile(path) //nolint:gosec // the counter's own file under the state folder
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the fix-it waits: %w", err)
	}
	var waiting []string
	if err := json.Unmarshal(raw, &waiting); err != nil ||
		slices.ContainsFunc(waiting, func(name string) bool { return !environmentPattern.MatchString(name) }) {
		return nil, fmt.Errorf("the fix-it waits file %s does not read; delete it to start the waits again", path)
	}
	return waiting, nil
}

// setWaiting marks or clears one environment's wait on a person, writing the file only when it changes.
func (c *Counter) setWaiting(environment string, waiting bool) error {
	names, err := c.loadWaiting()
	if err != nil {
		return err
	}
	if slices.Contains(names, environment) == waiting {
		return nil
	}
	if waiting {
		names = append(names, environment)
	} else {
		names = slices.DeleteFunc(names, func(name string) bool { return name == environment })
	}
	slices.Sort(names)
	raw, _ := json.Marshal(names)
	return c.write(waitingName, raw)
}

// store replaces the counts file whole. A map of names to numbers always encodes.
func (c *Counter) store(counts map[string]int) error {
	raw, _ := json.Marshal(counts)
	return c.write(fileName, raw)
}

// write replaces one file of the folder whole: the bytes go to a synced temporary file (mode 0600, as CreateTemp
// makes it) that is then renamed over it, so a crash never leaves part of a file.
func (c *Counter) write(name string, raw []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(c.path), ".tries-*")
	if err != nil {
		return fmt.Errorf("writing the fix-it counts: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, written := temp.Write(raw)
	if err := errors.Join(written, temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("writing the fix-it counts: %w", err)
	}
	if err := os.Rename(temp.Name(), filepath.Join(filepath.Dir(c.path), name)); err != nil {
		return fmt.Errorf("writing the fix-it counts: %w", err)
	}
	return nil
}
