package drivers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// The two ways a run database rests: SleepPause lets it pause when idle, SleepStayAwake keeps it on.
const (
	SleepPause     = "pause"
	SleepStayAwake = "stay_awake"
)

// What a wake says of the run database: it was asked to resume, or it answered.
const (
	DatabaseWaking = "waking"
	DatabaseAwake  = "awake"
)

// The states of the two halves of an emergency stop: the flag the guard reads and the cap on running copies.
const (
	FlagRaised       = "raised"
	FlagCleared      = "cleared"
	CapacityLowered  = "lowered"
	CapacityRestored = "restored"
	HalfFailed       = "failed"
)

// The interfaces below are what a location gate may ask of a driver beyond the B28 table. A driver that has none of
// one is asked nothing: the gate answers that the cloud step failed.

// SleepSetter is a driver that sets how an environment's run database rests, SleepPause or SleepStayAwake.
type SleepSetter interface {
	SetSleep(ctx context.Context, environment EnvironmentRef, mode string) error
}

// DatabaseWaker is a driver that wakes an environment's run database and says, within a few seconds, whether it is
// waking or awake. It never waits for the resume.
type DatabaseWaker interface {
	WakeDatabase(ctx context.Context, environment EnvironmentRef) (string, error)
}

// Asked is who asked for a stop or its release, and when: the kind and id of the key, never the key, and the person
// it belongs to when there is one. Issued is when that person signed the request, zero when nobody signed one.
type Asked struct {
	Kind   string
	Key    string
	Person string
	At     time.Time
	Issued time.Time
}

// ErrOldRelease refuses a release that was signed before the emergency stop in force began.
var ErrOldRelease = errors.New("drivers: the release was signed before the emergency stop in force began")

// StopHalves is each half of an emergency stop, or of its release, by itself, so a half that failed is never called
// stopped. Already says it was so before.
type StopHalves struct {
	Flag     string
	Capacity string
	Already  bool
}

// Whole says whether both halves are as asked.
func (h StopHalves) Whole() bool { return h.Flag != HalfFailed && h.Capacity != HalfFailed }

// Stopper is a driver that raises an emergency stop, the flag first and then the cap, and releases one, the cap first
// and then the flag. It gives an error only when neither half was done, ErrOldRelease among them.
type Stopper interface {
	RaiseStop(ctx context.Context, environment EnvironmentRef, asked Asked) (StopHalves, error)
	ReleaseStop(ctx context.Context, environment EnvironmentRef, asked Asked) (StopHalves, error)
}

// Part is one part of an environment by its gate-upload.json KeptPart kind and its name, never an ARN or an address.
type Part struct {
	Kind string
	Name string
}

// PartNamer is a driver that names, in the location gate's own words, every part of an environment its Remove leaves.
type PartNamer interface {
	KeptParts(ctx context.Context, environment EnvironmentRef) ([]Part, error)
}

// PinLimitError refuses a deploy, or one keep more, that would leave more older releases with runs that are not
// finished than may be held at once.
type PinLimitError struct {
	Releases int
	Allowed  int
	Runs     int64
	Oldest   string
}

func (e *PinLimitError) Error() string {
	return fmt.Sprintf("%d older releases would have runs that are not finished and %d may, %d runs in all, the oldest "+
		"since %s", e.Releases, e.Allowed, e.Runs, e.Oldest)
}

// RoomChecker is a driver that says before anything is changed whether an environment may take a release more. It gives
// a PinLimitError when it may not. An environment that is not there, or whose guard gives no answer, has room.
type RoomChecker interface {
	DeployRoom(ctx context.Context, at Location, environment Environment, digest string) error
}

// PinChoice is what a person says of the waiting runs of one release: they stay, or Cancel ends them.
type PinChoice struct {
	Release string
	Cancel  bool
}

// PinsChosen is what a choice did: whether it was so before, how many waiting runs ended, the runs that stay because a
// write of theirs has no known outcome, and whether more are left for the next request.
type PinsChosen struct {
	Already bool
	Ended   int
	Stays   []string
	More    bool
}

// PinChooser is a driver that does a person's choice for the waiting runs of one release. It gives a PinLimitError when
// no release more can be kept.
type PinChooser interface {
	ChoosePins(ctx context.Context, environment EnvironmentRef, choice PinChoice, asked Asked) (PinsChosen, error)
}

// ReleasePuller is a driver that tells an environment's guard a person pulled a release, so no waiting run goes on on
// it. Telling it twice changes nothing.
type ReleasePuller interface {
	PullRelease(ctx context.Context, environment EnvironmentRef, digest string, asked Asked) error
}

// FolderDays is how many days run folders are kept: Set by the gate, and InForce when a signed plan keeps them longer.
// Already says the same days were set before.
type FolderDays struct {
	Set     int
	InForce int
	Already bool
}

// FolderKeeper is a driver that sets how many days run folders are kept after their run is resolved, 14 to 30. It
// deletes nothing. It gives ErrShorter when Egret asks for less than is set.
type FolderKeeper interface {
	KeepRunFolders(ctx context.Context, environment EnvironmentRef, days int, asked Asked) (FolderDays, error)
}

// The refusals of a FolderKeeper.
var (
	ErrShorter    = errors.New("drivers: only a person shortens how long run folders are kept")
	ErrFolderDays = errors.New("drivers: run folders are kept 14 to 30 days")
)

// PinReader is a driver that says what the runs of an environment that are not finished need: counts, times and release
// digests only.
type PinReader interface {
	ReadPins(ctx context.Context, environment EnvironmentRef) (contract.PinnedRuns, error)
}

// RunsWaitingError refuses to take away what runs that are not finished still need. It matches ErrPinned.
type RunsWaitingError struct {
	Runs   int64
	Oldest string
}

func (e *RunsWaitingError) Error() string {
	return fmt.Sprintf("%s: %d not finished, the oldest started at %s", ErrPinned.Error(), e.Runs, e.Oldest)
}

// Unwrap gives ErrPinned.
func (*RunsWaitingError) Unwrap() error { return ErrPinned }

// MissingRightError is an operation the cloud refused because the gate's role lacks one right, which it names.
type MissingRightError struct {
	Right string
	Err   error
}

func (e *MissingRightError) Error() string {
	return "the role of this location is not granted " + e.Right + ": " + e.Err.Error()
}

// Unwrap gives the refusal of the cloud.
func (e *MissingRightError) Unwrap() error { return e.Err }

// Why an image is needed. NeededUnknown is an image nobody can call free, as what needs it could not be read in full.
const (
	NeededLive     = "live"
	NeededRun      = "waiting-run"
	NeededRollback = "rollback"
	NeededUnknown  = "unknown"
)

// Image is one agent image an environment was given, by digest, and what needs it; empty when it is safe to delete.
type Image struct {
	Digest string
	Needed string
}

// ImageReporter is a driver that says which images of an environment are still needed. It reads and changes nothing.
// Approved are the images of the last approved releases, nil when nobody could read them.
type ImageReporter interface {
	Images(ctx context.Context, environment EnvironmentRef, approved []string) ([]Image, error)
}

// Restorer is a driver whose Deploy may be held back by the releases that hold waiting runs. Restore deploys a kept
// image again as Deploy does, and is never held back by them: a way back must stay open whatever waits.
type Restorer interface {
	Restore(ctx context.Context, environment EnvironmentRef, image ImageRef) (Release, error)
}

// Restore deploys a kept image again for a rollback, past the limit of older releases where the driver has one.
func Restore(ctx context.Context, driver Driver, environment EnvironmentRef, image ImageRef) (Release, error) {
	if restorer, ok := driver.(Restorer); ok {
		return restorer.Restore(ctx, environment, image)
	}
	return driver.Deploy(ctx, environment, image)
}

// GoingBack is a driver whose every deploy is a rollback, as Restore does it.
func GoingBack(driver Driver) Driver { return goingBack{driver} }

type goingBack struct{ Driver }

func (b goingBack) Deploy(ctx context.Context, environment EnvironmentRef, image ImageRef) (Release, error) {
	return Restore(ctx, b.Driver, environment, image)
}
