// Package seams holds the frozen Go seams of the runtime road (FR-9): the interfaces the parallel slices code
// against, the values they pass and an in-memory fake of each (fakes.go). Every time a seam reads comes from an
// injected Now. A seam changes only through the lead, as a spec change. The shared contract tests every fake and every
// real implementation pass live in seams/seamstest.
package seams

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Now is the clock a seam reads; tests inject a fixed one and never sleep.
type Now func() time.Time

// The errors every seam answers with: a value it does not hold, a write-once value stored with other bytes, and a
// sequence not newer than the last one.
var (
	ErrNotFound = errors.New("seams: not found")
	ErrExists   = errors.New("seams: already stored with other bytes")
	ErrOld      = errors.New("seams: sequence not newer than the last one")
)

// SignerKind is who signed a release or a request: a person with a presence key, the silent test key, or CI.
type SignerKind string

// The signer kinds.
const (
	SignerPerson  SignerKind = "person"
	SignerTestKey SignerKind = "test-key"
	SignerCI      SignerKind = "ci"
)

// Stage is where a release on the runtime road stands, the progress stage of observed state.
type Stage string

// The progress stages.
const (
	StageReceived   Stage = "received"
	StageBuilding   Stage = "building"
	StageInstalling Stage = "installing"
	StageStarting   Stage = "starting"
	StageTesting    Stage = "testing"
	StageLive       Stage = "live"
	StageFailed     Stage = "failed"
)

// SignedBy is who signed a bundle under the current trust policy: the key ids that verified, the distinct
// keys[].person ids in key order, the signer kind and the policy the keys came from.
type SignedBy struct {
	KeyIDs         []string
	Persons        []string // distinct keys[].person ids, in key order
	Kind           SignerKind
	PolicyDigest   string
	PolicySequence int64
	Policy         contract.TrustPolicy
}

// PolicySigners verifies a DSSE bundle of payload type pt under the keys of the current trust policy.
// Implemented by policyapi.Signers(store chain.PolicyStore) in policyapi/summary.go (W0E), so slice B never edits
// handler.go.
type PolicySigners func(ctx context.Context, bundle []byte, pt dsse.PayloadType) (SignedBy, error)

// PeopleDocument is one signed people document as the server stores it.
type PeopleDocument struct {
	Digest      string // sha256 of Payload
	Project     string
	Environment string
	People      []string
	Payload     []byte
	Bundle      []byte
}

// PeopleStore keeps people documents write-once by digest.
type PeopleStore interface {
	// Put is write-once by digest; same bytes again is nil; other bytes ErrExists.
	Put(ctx context.Context, doc PeopleDocument) error
	Get(ctx context.Context, digest string) (PeopleDocument, error) // ErrNotFound
}

// Purpose is what a passkey challenge confirms.
type Purpose string

// The passkey purposes.
const (
	PurposeGoLive   Purpose = "go-live"
	PurposeWidening Purpose = "widening"
	PurposeShow     Purpose = "show"
	PurposeView     Purpose = "view"
)

// Challenge is one server-made passkey challenge, bound to one purpose and one digest or nonce.
type Challenge struct {
	ID        string
	Bytes     []byte // 32 random bytes
	Purpose   Purpose
	Binding   string // release digest, policy digest or view-link nonce
	RPID      string
	ExpiresAt time.Time // issued + 2 minutes
}

// Assertion is a WebAuthn assertion answering one challenge.
type Assertion struct {
	ChallengeID       string
	CredentialID      []byte
	ClientDataJSON    []byte
	AuthenticatorData []byte
	Signature         []byte
}

// PasskeyVerifier makes challenges and verifies the server passkey assertions answering them.
type PasskeyVerifier interface {
	Challenge(ctx context.Context, purpose Purpose, binding string) (Challenge, error)
	// Verify spends the challenge and returns the policy person id the credential belongs to.
	Verify(ctx context.Context, purpose Purpose, binding string, a Assertion) (person string, err error)
}

// DiffFile is one changed file of a source diff, with its added and removed line counts.
type DiffFile struct {
	Path           string
	Added, Removed int
}

// DiffLine is one line of a source diff.
type DiffLine struct {
	Op   byte // '+', '-' or ' '
	File string
	Text string
}

// Diff is the line diff between two uploaded source archives.
type Diff struct {
	FromSource, ToSource string
	Files                []DiffFile
	Lines                []DiffLine // at most the maxLines asked for
	TotalLines           int
	Cut                  bool
}

// AIMark is the "changed by the AI" mark of one environment.
type AIMark struct {
	Environment      string
	ReleasesByAI     int
	LastPersonSigned string // release digest, empty when none
	Current          string
}

// DiffSource gives the AI mark and the diff since the last person-signed release.
type DiffSource interface {
	Mark(ctx context.Context, environment string) (AIMark, error)
	AIDiff(ctx context.Context, environment string, maxLines int) (Diff, error)
}

// TryCounter counts consecutive failed staging tries per environment.
type TryCounter interface {
	Failed(ctx context.Context, environment string) (int, error) // returns the new count
	Live(ctx context.Context, environment string) error          // resets to 0
	Count(ctx context.Context, environment string) (int, error)  // 0 for unknown or empty
}

// Confirmation is a person's Go live confirmation of one production release.
type Confirmation struct {
	ReleaseDigest string
	Environment   string
	Person        string
	At            time.Time
}

// GoLiveConfirmations keeps the production releases waiting to go live and their confirmations.
type GoLiveConfirmations interface {
	Wait(ctx context.Context, environment, releaseDigest string) error
	Waiting(ctx context.Context, releaseDigest string) (environment string, ok bool, err error)
	Confirm(ctx context.Context, c Confirmation) error // a second confirm of the same digest is nil and changes nothing
	Confirmed(ctx context.Context, releaseDigest string) (Confirmation, bool, error)
}

// Widening is a widening policy change held until a person confirms it.
type Widening struct {
	Digest            string
	PreviousDigest    string
	Signed            chain.Signed
	PeopleAdded       int
	DomainsAdded      []string
	EnvironmentsAdded []string
	LimitsRaised      bool
	StoredAt          time.Time
}

// PendingWidenings holds the one widening waiting for a confirmation.
type PendingWidenings interface {
	Hold(ctx context.Context, w Widening) error // replaces any waiting widening
	Waiting(ctx context.Context) (Widening, bool, error)
	// Confirm is ErrNotFound unless digest is the waiting one.
	Confirm(ctx context.Context, digest, person string) (chain.Signed, error)
}

// ApprovedRelease is one release approved for an environment whose source the server still holds.
type ApprovedRelease struct {
	Digest       string
	SourceDigest string
	Environment  string
	Sequence     int64
	ApprovedAt   time.Time
	Serving      bool
}

// ApprovedReleases lists the releases a rollback may go back to.
type ApprovedReleases interface {
	// Last returns at most n (n <= 5) releases approved for the environment whose source is still held, newest first.
	Last(ctx context.Context, environment string, n int) ([]ApprovedRelease, error)
}

// Statement is one Egret statement the server recorded.
type Statement struct {
	Sequence     int64
	Digest       string
	KeyID        string
	IssuedAt     time.Time
	ExpiresAt    time.Time
	CompanyState string
}

// StatementLog records the Egret statements in rising order.
type StatementLog interface {
	Record(ctx context.Context, s Statement) error // ErrOld when Sequence <= the last recorded
	Latest(ctx context.Context) (Statement, bool, error)
}

// PausedKey is a strict key paused from production while its removal waits to be final.
type PausedKey struct {
	KeyID   string
	Person  string
	Since   time.Time
	FinalAt time.Time
}

// PausedKeys lists the keys paused from production.
type PausedKeys interface {
	Paused(ctx context.Context) ([]PausedKey, error)
}

// ObservedSources fills the observed-state blocks of the runtime road; a nil or empty answer leaves the block out.
type ObservedSources interface {
	Limits(ctx context.Context) *egret.ObservedLimits
	RemovalsPending(ctx context.Context) *egret.ObservedRemovals
	FixIt(ctx context.Context) []egret.ObservedFixIt
	AIMarks(ctx context.Context) []egret.ObservedAIMark
	TestEnvs(ctx context.Context) []egret.ObservedTestEnv
	Progress(ctx context.Context) []egret.ObservedProgress
	Statement(ctx context.Context) *egret.ObservedStatement
	C9Refused(ctx context.Context) *egret.ObservedC9Refused
}

// DesiredUpload is one desired state taken on the runtime road, checked and signed, ready to run.
type DesiredUpload struct {
	Environment    string
	Envelope       []byte // the DSSE desired-state envelope as received
	Desired        egret.DesiredState
	ReleaseBundle  []byte
	ApprovalBundle []byte
	Signed         SignedBy
	ReceivedAt     time.Time
}

// Outcome is how a desired upload ended.
type Outcome struct {
	Stage   Stage
	Code    string // empty when accepted
	Pending bool   // production waiting for the Go live confirmation
}

// DesiredRunner runs the verify, check, admit, reconcile, gate and execute pipeline for one desired upload.
type DesiredRunner interface {
	Run(ctx context.Context, up DesiredUpload) Outcome
}
