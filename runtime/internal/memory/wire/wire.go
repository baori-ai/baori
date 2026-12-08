// Package wire is the memory: 1 wire between the guard and a memory driver, in Go: the record a driver stores, the
// eight calls and their answers. A driver is simple storage; every memory rule lives in the guard.
package wire

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"
)

// A byte copy of packages/contract/schema/memory-driver.json, because go:embed cannot reach outside this module. A
// test holds the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../../packages/contract/schema/memory-driver.json memory-driver.schema.json
//go:embed memory-driver.schema.json
var contractSchema []byte

// Schema is the embedded copy of the memory wire schema. Its $ref reach into the plan schema.
func Schema() []byte {
	return contractSchema
}

// Version is the only memory wire version this guard speaks.
const Version = 1

// The eight calls of the wire. ScanRelock pages through one memory for the re-lock sweep (FR-56).
const (
	CallGet           = "get"
	CallPutIfVersion  = "putIfVersion"
	CallDelete        = "delete"
	CallDeleteSubject = "deleteSubject"
	CallListSubject   = "listSubject"
	CallScanExpired   = "scanExpired"
	CallCount         = "count"
	CallScanRelock    = "scanRelock"
)

// Calls lists the eight calls in the order the contract lists them.
func Calls() []string {
	return []string{
		CallGet, CallPutIfVersion, CallDelete, CallDeleteSubject, CallListSubject, CallScanExpired, CallCount,
		CallScanRelock,
	}
}

// The outcomes of putIfVersion, the trust labels of a field and the reasons a call can fail.
const (
	OutcomeStored     = "stored"
	OutcomeConflict   = "conflict"
	TrustTrusted      = "trusted"
	TrustUntrusted    = "untrusted"
	ReasonUnavailable = "unavailable"
	ReasonInvalid     = "invalid"
)

// Declaration is what a driver says about itself when the guard starts it.
type Declaration struct {
	Memory  int    `json:"memory"`
	Driver  string `json:"driver"`
	Durable bool   `json:"durable"`
}

// ErrVersion marks a driver that speaks a wire version this guard does not.
var ErrVersion = errors.New("the memory driver speaks a wire version this guard does not")

// CheckDeclaration refuses a driver whose wire version this guard does not know, with a sentence naming both.
func CheckDeclaration(d Declaration) error {
	if d.Memory == Version {
		return nil
	}
	return fmt.Errorf("%w: the driver %q speaks memory: %d, and this guard speaks memory: %d",
		ErrVersion, d.Driver, d.Memory, Version)
}

// Key is what makes a record unique: the tenant, the memory and the subject's kind and digest.
type Key struct {
	Tenant        string `json:"tenant"`
	Memory        string `json:"memory"`
	SubjectKind   string `json:"subjectKind"`
	SubjectDigest string `json:"subjectDigest"`
}

// Subject names one subject in one tenant, for deleteSubject and listSubject.
type Subject struct {
	Tenant        string `json:"tenant"`
	SubjectKind   string `json:"subjectKind"`
	SubjectDigest string `json:"subjectDigest"`
}

// Learning holds the hooks of the learning loop on a record: its state, its origin (run, person or learned), and
// for a learned entry its lesson, evidence and approver, and its entry version. A record with no block reads as
// origin run, state approved.
type Learning struct {
	State        string   `json:"state"`
	Origin       string   `json:"origin"`
	Lesson       string   `json:"lesson,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
	ApprovedBy   string   `json:"approvedBy,omitempty"`
	EntryVersion int      `json:"entryVersion,omitempty"`
}

// Envelope is what the guard keeps beside the fields. A driver stores it as it is.
type Envelope struct {
	Written      time.Time              `json:"written"`
	Run          string                 `json:"run"`
	Agent        string                 `json:"agent"`
	AgentVersion string                 `json:"agentVersion"`
	WrittenBy    string                 `json:"writtenBy,omitempty"`
	Trust        map[string]string      `json:"trust"`
	Ops          []string               `json:"ops"`
	Dates        map[string][]time.Time `json:"dates,omitempty"`
	Sealed       []string               `json:"sealed,omitempty"`
	Learning     *Learning              `json:"learning,omitempty"`
}

// Body is what a driver stores for a record: the fields, personal ones sealed, and the envelope.
type Body struct {
	Fields   map[string]any `json:"fields"`
	Envelope Envelope       `json:"envelope"`
}

// Record is one stored record with its version.
type Record struct {
	Key     Key        `json:"key"`
	Version int        `json:"version"`
	Expires *time.Time `json:"expires,omitempty"`
	Body    Body       `json:"body"`
}

// Put stores a body only when the record's version is still Expected, 0 when it must not exist yet.
//
// Replaces is set only by the re-lock sweep and subject re-keying, when a subject digest moves to a newer memory key:
// in one transaction the store writes the record at Key and deletes the record at Replaces. When a record at Key
// already exists the newer version wins: the put answers a conflict, and the replaced record is still deleted.
// Replaces must be in the same tenant as Key.
type Put struct {
	Key      Key
	Expected int
	Expires  *time.Time
	Body     Body
	Replaces *Key
}

// ErrReplaces marks a put whose Replaces names another tenant's record.
var ErrReplaces = errors.New("a put may only replace a record of its own tenant")

// CheckReplaces refuses a put that replaces a record in another tenant, and says whether the put replaces another
// record at all.
func (p Put) CheckReplaces() (bool, error) {
	if p.Replaces == nil || *p.Replaces == p.Key {
		return false, nil
	}
	if p.Replaces.Tenant != p.Key.Tenant {
		return false, ErrReplaces
	}
	return true, nil
}

// PutResult says whether a put was stored, and the version now stored.
type PutResult struct {
	Outcome string `json:"outcome"`
	Version int    `json:"version"`
}

// Scan asks for the keys of the records whose expiry is before Now.
type Scan struct {
	Tenant string
	Now    time.Time
	Limit  int
}

// CountOf asks how many records a tenant holds, of one memory when Memory is set.
type CountOf struct {
	Tenant string
	Memory string
}

// MaxRelockLimit is the most records one scanRelock page returns, and the page size of a scan that names none.
const MaxRelockLimit = 1000

// RelockScan asks for one page of the records of one memory and subject kind in a tenant, in subject digest order,
// after the cursor After (exclusive; empty starts at the first record), at most Limit records.
type RelockScan struct {
	Tenant, Memory, Kind string
	After                string
	Limit                int
}

// Bounded is the page size a driver uses: Limit within 1..MaxRelockLimit, MaxRelockLimit when none is given.
func (s RelockScan) Bounded() int {
	if s.Limit <= 0 || s.Limit > MaxRelockLimit {
		return MaxRelockLimit
	}
	return s.Limit
}

// RelockPage is one page of a relock scan: its records in digest order, the cursor of the next page (the digest of
// the last record) and Done when no record sorts after this page.
type RelockPage struct {
	Records []Record
	Next    string
	Done    bool
}

// PageOf cuts a page from records in digest order that hold up to one more than the bounded limit: the extra record
// only says the page is not the last.
func PageOf(scan RelockScan, found []Record) RelockPage {
	limit := scan.Bounded()
	if len(found) <= limit {
		return RelockPage{Records: found, Done: true}
	}
	found = found[:limit]
	return RelockPage{Records: found, Next: found[len(found)-1].Key.SubjectDigest}
}

// Driver is the seam a memory store sits behind: the eight calls and nothing more.
type Driver interface {
	Declare() Declaration
	Get(ctx context.Context, key Key) (Record, bool, error)
	PutIfVersion(ctx context.Context, put Put) (PutResult, error)
	Delete(ctx context.Context, key Key) (int, error)
	DeleteSubject(ctx context.Context, subject Subject) (int, error)
	ListSubject(ctx context.Context, subject Subject) ([]Record, error)
	ScanExpired(ctx context.Context, scan Scan) ([]Key, error)
	Count(ctx context.Context, of CountOf) (int, error)
	ScanRelock(ctx context.Context, scan RelockScan) (RelockPage, error)
}
