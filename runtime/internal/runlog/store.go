package runlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// errEnvironment refuses an environment name the contract does not allow, so no path is built from it.
var errEnvironment = errors.New("runlog: the environment name is not one the run log keeps")

// fileExt is the extension of one run's file.
const fileExt = ".json"

// Store is the run log on disk under BAORI_RUN_LOG_DIR: one folder per environment and one file per run, named by the
// run's start time and id, so a listing is ordered without reading a file. Only Writer writes to it, after cleaning;
// the connector reads it. Files are 0600 and folders 0700.
type Store struct {
	Dir string
	Now func() time.Time

	// runCap and envCap override MaxRunBytes and MaxEnvBytes in tests.
	runCap int
	envCap int64
	mu     sync.Mutex
	stems  map[string]string
}

// stemOf is a run file's name without its extension: the start time in 19 digits of Unix nanoseconds, then the id.
// It is also the read cursor.
func stemOf(started time.Time, runID string) string {
	return fmt.Sprintf("%019d_%s", max(started.UnixNano(), 0), runID)
}

// parseStem reads a file name back into its start time and run id.
func parseStem(name string) (time.Time, string, string, bool) {
	stem, ok := strings.CutSuffix(name, fileExt)
	if !ok || !cursorPattern.MatchString(stem) {
		return time.Time{}, "", "", false
	}
	nanos, err := strconv.ParseInt(stem[:19], 10, 64)
	if err != nil {
		return time.Time{}, "", "", false
	}
	return time.Unix(0, nanos).UTC(), stem[20:], stem, true
}

// folder is the environment's folder, or an error for a name the contract does not allow.
func (s *Store) folder(environment string) (string, error) {
	if !envPattern.MatchString(environment) {
		return "", errEnvironment
	}
	return filepath.Join(s.Dir, environment), nil
}

// stems lists the run file stems of an environment, newest first. A missing folder holds none.
func (s *Store) list(environment string) ([]string, error) {
	folder, err := s.folder(environment)
	if err != nil {
		return nil, err
	}
	found, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("runlog: listing the run log of %s: %w", environment, err)
	}
	stems := make([]string, 0, len(found))
	for _, file := range found {
		if _, _, stem, ok := parseStem(file.Name()); ok && file.Type().IsRegular() {
			stems = append(stems, stem)
		}
	}
	slices.Sort(stems)
	slices.Reverse(stems)
	return stems, nil
}

// append adds one cleaned step to its run, within the caps: a run past MaxSteps or MaxRunBytes takes no more steps, and
// the oldest runs of the environment are deleted while it holds more than MaxEnvBytes.
func (s *Store) append(environment, runID string, started time.Time, step entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	folder, err := s.folder(environment)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return fmt.Errorf("runlog: making the run log folder: %w", err)
	}
	stem, err := s.stem(environment, runID, started)
	if err != nil {
		return err
	}
	path := filepath.Join(folder, stem+fileExt)
	run, err := readRun(path)
	if errors.Is(err, fs.ErrNotExist) {
		run, err = contract.RunLogRunDef{
			RunID: contract.RunLogRunIdDef(runID), Environment: environment,
			StartedAt: contract.UtcTime(utc(started)), Steps: []contract.RunLogStepDef{},
		}, nil
	}
	if err != nil || len(run.Steps) >= MaxSteps {
		return err
	}
	raw, ok := s.withStep(run, step)
	if !ok {
		return nil
	}
	if err := writeFile(folder, path, raw); err != nil {
		return err
	}
	return s.capEnvironment(environment, stem)
}

// withStep encodes the run with the step added, without its answer when the answer would pass the run cap, and false
// when even that passes it.
func (s *Store) withStep(run contract.RunLogRunDef, step entry) ([]byte, bool) {
	limit := s.runCap
	if limit <= 0 {
		limit = MaxRunBytes
	}
	one := contract.RunLogStepDef{
		Index: int64(len(run.Steps)), Step: step.Step, Code: step.Code, TraceID: step.TraceID,
		RecordedAt: contract.UtcTime(utc(step.At)),
	}
	if step.Answer != "" {
		one.Answer = &contract.RunLogAnswerDef{Text: step.Answer, OutsideText: json.RawMessage("true")}
	}
	for range 2 {
		run.Steps = append(run.Steps[:one.Index], one)
		raw, err := json.Marshal(run)
		if err == nil && len(raw) <= limit {
			return raw, true
		}
		one.Answer = nil
	}
	return nil, false
}

// stem finds the file stem of a run, or names a new one from its start time.
func (s *Store) stem(environment, runID string, started time.Time) (string, error) {
	key := environment + "/" + runID
	if stem, ok := s.stems[key]; ok {
		return stem, nil
	}
	stems, err := s.list(environment)
	if err != nil {
		return "", err
	}
	stem := stemOf(started, runID)
	for _, held := range stems {
		if _, id, _, _ := parseStem(held + fileExt); id == runID {
			stem = held
			break
		}
	}
	if s.stems == nil {
		s.stems = map[string]string{}
	}
	s.stems[key] = stem
	return stem, nil
}

// capEnvironment deletes the oldest runs, never the one just written, while the environment holds more than its cap.
func (s *Store) capEnvironment(environment, keep string) error {
	limit := s.envCap
	if limit <= 0 {
		limit = MaxEnvBytes
	}
	folder, _ := s.folder(environment)
	stems, err := s.list(environment)
	if err != nil {
		return err
	}
	sizes, total := make([]int64, len(stems)), int64(0)
	for i, stem := range stems {
		if info, err := os.Stat(filepath.Join(folder, stem+fileExt)); err == nil {
			sizes[i], total = info.Size(), total+info.Size()
		}
	}
	var failures []error
	for i := len(stems) - 1; i >= 0 && total > limit; i-- {
		if stems[i] == keep {
			continue
		}
		failures = append(failures, s.remove(environment, stems[i]))
		total -= sizes[i]
	}
	return errors.Join(failures...)
}

// remove deletes one run's file and forgets its stem.
func (s *Store) remove(environment, stem string) error {
	folder, err := s.folder(environment)
	if err != nil {
		return err
	}
	_, runID, _, _ := parseStem(stem + fileExt)
	delete(s.stems, environment+"/"+runID)
	if err := os.Remove(filepath.Join(folder, stem+fileExt)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("runlog: deleting a run of %s: %w", environment, err)
	}
	return nil
}

func readRun(path string) (contract.RunLogRunDef, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the path is built from the run log folder and a checked stem
	if err != nil {
		return contract.RunLogRunDef{}, err //nolint:wrapcheck // the caller tells a missing file by fs.ErrNotExist
	}
	var run contract.RunLogRunDef
	if err := json.Unmarshal(raw, &run); err != nil {
		return contract.RunLogRunDef{}, fmt.Errorf("runlog: reading a run file: %w", err)
	}
	return run, nil
}

// writeFile writes a run file whole, through a temporary file renamed over it, so a reader never sees half of one.
func writeFile(folder, path string, raw []byte) error {
	temp, err := os.CreateTemp(folder, ".run-*")
	if err != nil {
		return fmt.Errorf("runlog: writing a run file: %w", err)
	}
	_, writeErr := temp.Write(raw)
	closeErr := temp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = os.Remove(temp.Name())
		return fmt.Errorf("runlog: writing a run file: %w", err)
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		_ = os.Remove(temp.Name())
		return fmt.Errorf("runlog: writing a run file: %w", err)
	}
	return nil
}

func utc(at time.Time) string {
	return at.UTC().Format(time.RFC3339Nano)
}
