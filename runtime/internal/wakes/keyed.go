package wakes

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// BranchPrefix starts the name of every branch wake, and no other.
const BranchPrefix = "branch-"

// WaitDeadlinePrefix starts the name of every wait-deadline wake, and no other. It is not the ticket deadline's
// "deadline-", so the two never share a keyed handler.
const WaitDeadlinePrefix = "waitdue-"

// PathKeySize is how many hex characters of a path's hash a branch or wait-deadline name carries.
const PathKeySize = 12

// ErrKeyedName refuses a branch or wait-deadline name that cannot be read back from the name alone.
var ErrKeyedName = errors.New("the keyed wake name does not fit")

// BranchKey names one branch of one parallel group of a run: the run, the group's step path and the branch's place
// among the group's children, from 0.
type BranchKey struct {
	Run    string
	Group  string
	Branch int
}

// Keyed is what a branch or wait-deadline name gives back from the name alone: the run, the PathKey of the group or
// step path, and the branch place or the attempt.
type Keyed struct {
	Run    string
	Path   string
	Number int
}

// Invoker starts one keyed wake in its own invocation at once rather than at a time, as a Lambda async self-invoke
// of its own function does, or a job execution on a cloud whose requests have a ceiling.
type Invoker interface {
	Invoke(ctx context.Context, wake Wake) error
}

// PathKey is the key a branch or wait-deadline name carries for a step path: the first PathKeySize hex characters of
// its SHA-256. A handler finds its group or step by the path whose PathKey matches.
func PathKey(path string) string {
	return hashed(path)[:PathKeySize]
}

// ForBranch is the one-time sweep wake that starts one branch of a parallel group in its own invocation, named
// branch-<run>-<path key>-<branch> in full, never hashed, so BranchOf reads it back. It refuses a run id that does
// not fit a name, a negative branch, or a name over NameLimit.
func ForBranch(key BranchKey, at time.Time) (Wake, error) {
	if key.Branch < 0 {
		return Wake{}, fmt.Errorf("%w: a branch place is a whole number from 0, found %d", ErrKeyedName, key.Branch)
	}
	return keyedWake(BranchPrefix, Keyed{Run: key.Run, Path: PathKey(key.Group), Number: key.Branch}, at)
}

// BranchOf reads a branch wake's run, group path key and branch place from its name; false when the name is not one.
func BranchOf(name string) (Keyed, bool) {
	return keyedOf(BranchPrefix, name, 0)
}

// ForWaitDeadline is the one-time sweep wake at the deadline of one attempt of a parked waitFor step, named
// waitdue-<run>-<path key>-<attempt> in full, so WaitDeadlineOf reads it back. It carries no step key, so a sweep
// never takes it for a check-back reminder. It refuses a run id that does not fit, an attempt below 1, or a name over
// NameLimit.
func ForWaitDeadline(step StepKey, at time.Time) (Wake, error) {
	if step.Attempt < 1 {
		return Wake{}, fmt.Errorf("%w: an attempt is a whole number from 1, found %d", ErrKeyedName, step.Attempt)
	}
	return keyedWake(WaitDeadlinePrefix, Keyed{Run: step.Run, Path: PathKey(step.Path), Number: step.Attempt}, at)
}

// WaitDeadlineOf reads a wait-deadline wake's run, step path key and attempt from its name; false when it is not one.
func WaitDeadlineOf(name string) (Keyed, bool) {
	return keyedOf(WaitDeadlinePrefix, name, 1)
}

func keyedWake(prefix string, keyed Keyed, at time.Time) (Wake, error) {
	name := prefix + keyed.Run + "-" + keyed.Path + "-" + strconv.Itoa(keyed.Number)
	if keyed.Run == "" || !fitting(name) {
		return Wake{}, fmt.Errorf("%w: a run id of %q gives a name over %d characters or outside 0-9, a-z, A-Z, '-', "+
			"'_' and '.'; use the run ids the guard mints", ErrKeyedName, keyed.Run, NameLimit)
	}
	return Wake{Kind: KindSweep, Name: name, At: at.UTC()}, nil
}

var keyedTail = regexp.MustCompile(`^(.+)-([0-9a-f]{12})-(0|[1-9][0-9]{0,8})$`)

func keyedOf(prefix, name string, least int) (Keyed, bool) {
	rest, found := strings.CutPrefix(name, prefix)
	parts := keyedTail.FindStringSubmatch(rest)
	if !found || parts == nil || !fitting(name) {
		return Keyed{}, false
	}
	number, _ := strconv.Atoi(parts[3])
	if number < least {
		return Keyed{}, false
	}
	return Keyed{Run: parts[1], Path: parts[2], Number: number}, true
}

// ResumePrefix starts the name of every resume wake, and no other.
const ResumePrefix = "resume-"

// ForResume is the wake that hands a run to the function version it started on, named resume-<run>-<version key>-0 in
// full, so ResumeOf reads the run back.
func ForResume(run, version string, at time.Time) (Wake, error) {
	return keyedWake(ResumePrefix, Keyed{Run: run, Path: PathKey(version)}, at)
}

// ResumeOf reads the run a resume wake hands over from its name; false when it is not one.
func ResumeOf(name string) (Keyed, bool) {
	return keyedOf(ResumePrefix, name, 0)
}
