package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The settings naming the folders the connector and the guard keep their files in.
const (
	// ConnectorDirSetting is the connector's own folder on its state volume. Only the connector reads it.
	ConnectorDirSetting = "BAORI_CONNECTOR_DIR"
	// ConnectorStateSetting is the connector's state file; its folder is the connector's folder when
	// ConnectorDirSetting is not set.
	ConnectorStateSetting = "BAORI_CONNECTOR_STATE"
	// AppliedDirSetting is the folder AppliedFile lives in, on a volume of its own: the connector writes it and the
	// guard reads it, mounted read-only, so the guard never sees the connector's own folder.
	AppliedDirSetting = "BAORI_APPLIED_DIR"
	// GuardStateSetting is the guard's own state folder, where DailyFile and DailyLockFile live. Only guards read it.
	GuardStateSetting = "BAORI_GUARD_STATE_DIR"
)

// ConnectorDir is the connector's own folder: BAORI_CONNECTOR_DIR, else the folder of BAORI_CONNECTOR_STATE, or ""
// when neither is set. The guard never reads it.
func ConnectorDir(env func(string) string) string {
	if dir := env(ConnectorDirSetting); dir != "" {
		return dir
	}
	if state := env(ConnectorStateSetting); state != "" {
		return filepath.Dir(state)
	}
	return ""
}

// AppliedDir is the folder AppliedFile lives in for the connector: BAORI_APPLIED_DIR, else the connector's own folder
// dir. The guard reads BAORI_APPLIED_DIR alone.
func AppliedDir(env func(string) string, dir string) string {
	if applied := env(AppliedDirSetting); applied != "" {
		return applied
	}
	return dir
}

// DailyFile is the file under the guard's state folder the day's run counts live in.
const DailyFile = "runs-per-day.json"

// DailyLockFile is the lock file beside DailyFile that every guard process sharing the folder holds while it reads
// and writes the day's counts.
const DailyLockFile = DailyFile + ".lock"

// lockWait is the most a guard waits for another guard sharing the folder to let go of the day's counts; past it the
// run is refused, as a count that cannot be kept is.
const lockWait = 10 * time.Second

// lockPoll is how often a waiting guard tries the lock again.
const lockPoll = 2 * time.Millisecond

// errLockBusy is the day's counts held by another guard for longer than lockWait.
var errLockBusy = errors.New("another guard sharing this state folder held the day's run count for too long")

// CodeRunsPerDay is the plain code a run refused by its applied most runs per day carries.
const CodeRunsPerDay = "runs-per-day-reached"

// ErrRunsPerDay marks a new run refused because its agent already started its most runs today; match it with
// errors.Is.
var ErrRunsPerDay = errors.New("the agent started its most runs for today")

// DailyRefusal is a run refused by runs.max_per_day: the agent, the most it may start in a UTC day and the plain next
// step.
type DailyRefusal struct {
	Agent string
	Most  int64
	Code  string
}

// Error gives the plain next step.
func (e *DailyRefusal) Error() string {
	return "this agent already started its " + strconv.FormatInt(e.Most, 10) + " runs for today, as its config " +
		"version allows; it starts runs again after midnight UTC, or send a config version with a higher " +
		"runs.max_per_day"
}

// Is matches ErrRunsPerDay.
func (e *DailyRefusal) Is(target error) bool {
	return target == ErrRunsPerDay
}

// DailyToken is the one count AdmitPlan spent on a run: the agent and the UTC day it was counted on. The zero token
// spent nothing. GiveBack takes it, so a count is given back to the day it was spent on and to no other.
type DailyToken struct {
	Agent string
	Day   string
}

// Daily counts the new runs of each agent per UTC day and refuses a run past the runs.max_per_day of the config version
// applied for the agent in this environment. Only an agent with an applied version is counted. The counts are kept in
// DailyFile in Dir, written whole by a temporary file and a rename, so a restart never resets the day; with no Dir they
// live in memory. Each read and write of the counts is done under DailyLockFile, so several guard processes sharing one
// state folder never admit more than the most between them. Its AdmitPlan fits engine.Options.AdmitPlan. It is safe
// for concurrent use.
type Daily struct {
	// Environment is the environment this guard serves.
	Environment string
	// Applied is the applied versions the most runs per day is read from, on every call.
	Applied *Store
	// Dir is the folder DailyFile is kept in; empty keeps the counts in memory.
	Dir string
	// Now is the clock the day is read on; nil is the system clock. The guard gives it the licence clock, which never
	// runs back, so setting the server clock back never gives a day its runs again.
	Now func() time.Time

	mu   sync.Mutex
	held map[string]int64
}

// AdmitPlan admits a new run of an agent with an applied version only while it started fewer runs today than its
// runs.max_per_day, counts it and gives the token of that count. An agent with no applied version is admitted, not
// counted, and gets the zero token. A count that cannot be kept refuses the run, so a lost write never lets a day run
// past its most.
func (d *Daily) AdmitPlan(p *plan.Plan) (DailyToken, error) {
	if d == nil || d.Applied == nil || p == nil {
		return DailyToken{}, nil
	}
	most, limited, err := d.mostOf(p.Agent)
	if err != nil || !limited {
		return DailyToken{}, err
	}
	return d.count(p.Agent, most)
}

// mostOf reads the most runs per day of the version applied for the agent, or false when none is applied.
func (d *Daily) mostOf(agent string) (int64, bool, error) {
	applied, found, err := d.Applied.Get(agent, d.Environment)
	if err != nil {
		return 0, false, fmt.Errorf("the applied config version cannot be read: %w", err)
	}
	if !found {
		return 0, false, nil
	}
	most, err := mostPerDay(applied)
	return most, err == nil, err
}

// count counts one more run of the agent today and gives its token, or refuses it when the agent already started
// most. Only today's counts are kept.
func (d *Daily) count(agent string, most int64) (DailyToken, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	unlock, err := d.lock()
	if err != nil {
		return DailyToken{}, fmt.Errorf("the day's run count cannot be read, so the run does not start: %w", err)
	}
	defer unlock()
	counts, err := d.load()
	if err != nil {
		return DailyToken{}, fmt.Errorf("the day's run count cannot be read: %w", err)
	}
	token := DailyToken{Agent: agent, Day: d.now().UTC().Format(time.DateOnly)}
	today := map[string]int64{}
	for key, count := range counts {
		if strings.HasSuffix(key, "/"+token.Day) {
			today[key] = count
		}
	}
	if today[token.key()] >= most {
		return DailyToken{}, &DailyRefusal{Agent: agent, Most: most, Code: CodeRunsPerDay}
	}
	today[token.key()]++
	if err := d.save(today); err != nil {
		return DailyToken{}, fmt.Errorf("the day's run count cannot be kept, so the run does not start: %w", err)
	}
	return token, nil
}

// GiveBack gives back the one count AdmitPlan spent, named by its token, for a run that was then not recorded, so a
// run that never started does not use up its day. Only the day the count was spent on is changed, and a count is
// never taken below zero: a day already past, or a count already given back, is left as it is. It takes the same lock
// as AdmitPlan, so a count given back is never lost to another guard counting at once. The zero token gives nothing
// back.
func (d *Daily) GiveBack(token DailyToken) error {
	if d == nil || token == (DailyToken{}) {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	unlock, err := d.lock()
	if err != nil {
		return fmt.Errorf("the day's run count cannot be read, so the run is not given back: %w", err)
	}
	defer unlock()
	counts, err := d.load()
	if err != nil {
		return fmt.Errorf("the day's run count cannot be read: %w", err)
	}
	key := token.key()
	if counts[key] <= 0 {
		return nil
	}
	kept := make(map[string]int64, len(counts))
	for name, count := range counts {
		kept[name] = count
	}
	kept[key]--
	if kept[key] == 0 {
		delete(kept, key)
	}
	return d.save(kept)
}

// key is where the token's count lives in DailyFile.
func (t DailyToken) key() string { return t.Agent + "/" + t.Day }

// lock holds DailyLockFile when the counts live in a folder; in memory the mutex alone is enough.
func (d *Daily) lock() (func(), error) {
	if d.Dir == "" {
		return func() {}, nil
	}
	return lockDaily(d.Dir)
}

// Count gives how many runs of the agent were counted on the UTC day of at.
func (d *Daily) Count(agent string, at time.Time) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	counts, err := d.load()
	return counts[agent+"/"+at.UTC().Format(time.DateOnly)], err
}

// lockPath is where DailyLockFile lives in dir.
func lockPath(dir string) string {
	return filepath.Join(dir, DailyLockFile)
}

func (d *Daily) now() time.Time {
	if d.Now == nil {
		return time.Now()
	}
	return d.Now()
}

// mostPerDay reads runs.max_per_day from the applied version, or the framework's starting value when it leaves it out.
func mostPerDay(applied Applied) (int64, error) {
	version, err := applied.Version()
	if err != nil {
		return 0, fmt.Errorf("the applied config version does not read: %w", err)
	}
	declaration, _ := DeclarationOf(KeyRunsPerDay)
	raw := declaration.FrameworkStart
	for _, value := range version.Values {
		if string(value.Key) == KeyRunsPerDay {
			raw = value.Value
		}
	}
	var most int64
	if err := json.Unmarshal(raw, &most); err != nil {
		return 0, fmt.Errorf("the applied runs.max_per_day does not read: %w", err)
	}
	return most, nil
}

func (d *Daily) load() (map[string]int64, error) {
	if d.Dir == "" {
		if d.held == nil {
			d.held = map[string]int64{}
		}
		return d.held, nil
	}
	raw, err := os.ReadFile(filepath.Join(d.Dir, DailyFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]int64{}, nil
	}
	if err != nil {
		return nil, err
	}
	counts := map[string]int64{}
	if err := json.Unmarshal(raw, &counts); err != nil {
		return nil, err
	}
	return counts, nil
}

func (d *Daily) save(counts map[string]int64) error {
	if d.Dir == "" {
		d.held = counts
		return nil
	}
	raw, err := json.Marshal(counts)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(d.Dir, ".runs-per-day-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if _, err := temp.Write(raw); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(d.Dir, DailyFile))
}
