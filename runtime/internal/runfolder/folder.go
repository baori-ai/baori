// Package runfolder is the run folder of section 7, B20: one folder per run, runs/<run-id>/, sorted by step, where the
// guard keeps a run's working files and its INDEX.md. Put, Get, List and RemoveRun reach only inside the run's own
// folder: a run id or a name that would leave it is refused before anything is touched. On one server the folder is
// local (Local); on --store memory it lives in the process (Inside). Business disks are never used for run folders.
package runfolder

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrOutside marks a run id or a name refused because it would reach outside the run's folder.
var ErrOutside = errors.New("the path is outside the run's folder")

// ErrNotFound marks a file the run's folder does not hold.
var ErrNotFound = errors.New("the run's folder holds no such file")

// Folder keeps the working files of runs, each under its run's folder.
type Folder interface {
	// Put writes a file under the run's folder, making its step folders, and replaces one already there.
	Put(ctx context.Context, run, name string, data []byte) error
	// Get reads a file of the run's folder.
	Get(ctx context.Context, run, name string) ([]byte, error)
	// List gives every file of the run's folder by name, sorted; none for a run with no folder.
	List(ctx context.Context, run string) ([]string, error)
	// Remove removes one file of the run's folder; a file not there is already removed.
	Remove(ctx context.Context, run, name string) error
	// RemoveRun removes the run's folder and everything in it; a run with none is already removed.
	RemoveRun(ctx context.Context, run string) error
}

// CheckRun refuses a run id that is empty or holds a path separator or a dot, so it names one folder under runs/.
func CheckRun(run string) error {
	if run == "" || strings.ContainsAny(run, `/\.:`) || strings.ContainsRune(run, 0) {
		return fmt.Errorf("run id %q: %w", run, ErrOutside)
	}
	return nil
}

// Check refuses a run id or a name that would leave the run's folder. A name is step folders and a file name joined by
// slashes: no part is empty, no step folder holds a dot, the file name does not start with one, and no part holds a
// backslash, a colon or a nul.
func Check(run, name string) error {
	if err := CheckRun(run); err != nil {
		return err
	}
	parts := strings.Split(name, "/")
	for i, part := range parts {
		last := i == len(parts)-1
		if part == "" || strings.ContainsAny(part, `\:`) || strings.ContainsRune(part, 0) ||
			(!last && strings.Contains(part, ".")) || (last && strings.HasPrefix(part, ".")) {
			return fmt.Errorf("name %q in run %s: %w", name, run, ErrOutside)
		}
	}
	return nil
}
