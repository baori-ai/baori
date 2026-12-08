// Package report builds the crypto report (FR-58): what protects this Baori server right now, in the one shape
// baori crypto prints, GET /api/crypto serves and the Crypto page shows. It holds algorithm names, key ids, dates and
// counts only, so no field can carry key material, a secret, a sealed value or personal data. It reads and changes
// nothing: the key store is only listed, and the connections are what the transit recorder saw.
package report

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// SpareText is what the report says while the suite names no spare long-lived algorithm.
const SpareText = "no spare yet"

// notRecorded stands in for a key exchange the connection did not tell us (a TLS 1.2 handshake does not).
const notRecorded = "not-recorded"

// Job is one job and the algorithm doing it.
type Job struct {
	Job       string `json:"job"`
	Algorithm string `json:"algorithm"`
}

// Accepted is an older algorithm still read until its end date.
type Accepted struct {
	Job       string `json:"job"`
	Algorithm string `json:"algorithm"`
	EndDate   string `json:"endDate"`
}

// VendorScheme is a vendor or protocol algorithm Baori only checks, and whether any connector in use needs it.
type VendorScheme struct {
	Name      string `json:"name"`
	Algorithm string `json:"algorithm"`
	Kind      string `json:"kind"`
	InUse     bool   `json:"inUse"`
}

// Connection is what one connection really agreed.
type Connection struct {
	Destination string    `json:"destination"`
	Class       string    `json:"class"`
	TLSVersion  string    `json:"tlsVersion"`
	KeyExchange string    `json:"keyExchange"`
	PostQuantum bool      `json:"postQuantum"`
	ObservedAt  time.Time `json:"observedAt"`
}

// Key is a key generation by id and dates, never its material.
type Key struct {
	Purpose       string     `json:"purpose"`
	KeyID         string     `json:"keyId"`
	Algorithm     string     `json:"algorithm"`
	Generation    string     `json:"generation"`
	ValidFrom     time.Time  `json:"validFrom"`
	AnnounceAt    *time.Time `json:"announceAt"`
	ValidTo       *time.Time `json:"validTo"`
	NextChangeDue *time.Time `json:"nextChangeDue"`
	Overdue       bool       `json:"overdue"`
}

// Relock is the sweep that moves sealed values to the newest memory key.
type Relock struct {
	Running   bool    `json:"running"`
	KeyID     *string `json:"keyId"`
	Remaining int     `json:"remaining"`
}

// KeyStore names the backend that holds the keys and whether it survives a restart.
type KeyStore struct {
	Backend    string `json:"backend"`
	Persistent bool   `json:"persistent"`
}

// Strict is the customer's stricter setting in use; a nil Floor means the suite's own floor.
type Strict struct {
	Floor        *string `json:"floor"`
	RequestLocks int     `json:"requestLocks"`
}

// Report is the crypto report. Its JSON is valid against crypto-report.schema.json.
type Report struct {
	Suite             string         `json:"suite"`
	Floor             string         `json:"floor"`
	EffectiveFloor    string         `json:"effectiveFloor"`
	Jobs              []Job          `json:"jobs"`
	StillAccepted     []Accepted     `json:"stillAccepted"`
	VendorSchemes     []VendorScheme `json:"vendorSchemes"`
	Spare             *string        `json:"spare"`
	SpareText         string         `json:"spareText"`
	Connections       []Connection   `json:"connections"`
	Keys              []Key          `json:"keys"`
	Relock            Relock         `json:"relock"`
	SingleLockRecords int            `json:"singleLockRecords"`
	KeyStore          KeyStore       `json:"keyStore"`
	Strict            Strict         `json:"strict"`
	GeneratedAt       time.Time      `json:"generatedAt"`
}

// RelockState is the progress of the re-lock sweep, from its progress record.
type RelockState struct {
	Running   bool
	KeyID     string
	Remaining int
}

// Inputs is everything Build reads. The caller (the guard's crypto wiring) fills it from the live process.
type Inputs struct {
	// Context bounds the key store listing; nil reads as context.Background().
	Context context.Context //nolint:containedctx // the seam's frozen Build signature carries no context
	// Suite is the suite in force; Vendor is the vendor list (suite.Vendor()).
	Suite  *suite.Suite
	Vendor []suite.VendorScheme
	// VendorInUse tells whether a connector in use needs the named vendor scheme; nil reads as none in use.
	VendorInUse func(name string) bool
	// EffectiveFloor is the higher of the shipped floor and the customer's stricter one; zero reads as the shipped
	// floor. StrictFloor is the customer's floor, nil when none. RequestLocks is 1 or 2; 0 reads as 1.
	EffectiveFloor suite.Version
	StrictFloor    *suite.Version
	RequestLocks   int
	// Agreements are what the connections really agreed, from transit's recorder.
	Agreements []transit.Agreement
	// Store is only listed. Rotation periods come from Suite.Rotation, or from the stricter periods when the
	// caller put a stricter suite in Suite.
	Store keystore.Store
	// Relock and SingleLockRecords come from the re-lock progress record and the memory store.
	Relock            RelockState
	SingleLockRecords int
	// KeyStore names the backend ("filestore", "awssm" or "memory") and whether it survives a restart.
	KeyStore KeyStore
	// Now is the time of the report; zero reads as the current time.
	Now time.Time
}

// Build makes the report. It returns an error, in one sentence, when the suite is missing or names a spare (the
// report has no way to describe one yet), or when the key store cannot be listed.
func Build(in Inputs) (Report, error) {
	if in.Suite == nil {
		return Report{}, errors.New("the crypto report needs the crypto suite; load it before asking for the report")
	}
	if in.Suite.Spare != nil {
		return Report{}, errors.New("the crypto suite names a spare algorithm, which the report cannot show yet; " +
			"update Baori")
	}
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	ctx := in.Context
	if ctx == nil {
		ctx = context.Background()
	}
	keys, err := keyRows(ctx, in, now)
	if err != nil {
		return Report{}, err
	}
	r := assemble(in, keys, now)
	return r, nil
}

// assemble puts the parts together once they are read.
func assemble(in Inputs, keys []Key, now time.Time) Report {
	locks := in.RequestLocks
	if locks != 2 {
		locks = 1
	}
	effective := in.EffectiveFloor
	if effective == (suite.Version{}) || effective.Less(in.Suite.Floor) {
		effective = in.Suite.Floor
	}
	r := Report{
		Suite: in.Suite.Version.String(), Floor: in.Suite.Floor.String(), EffectiveFloor: effective.String(),
		Jobs: jobRows(in.Suite), StillAccepted: acceptedRows(in.Suite), VendorSchemes: vendorRows(in),
		SpareText: SpareText, Connections: connectionRows(in.Agreements), Keys: keys,
		Relock:            Relock{Running: in.Relock.Running, Remaining: max(in.Relock.Remaining, 0)},
		SingleLockRecords: max(in.SingleLockRecords, 0), KeyStore: in.KeyStore,
		Strict: Strict{RequestLocks: locks}, GeneratedAt: now,
	}
	if in.Relock.KeyID != "" {
		id := in.Relock.KeyID
		r.Relock.KeyID = &id
	}
	if in.StrictFloor != nil {
		floor := in.StrictFloor.String()
		r.Strict.Floor = &floor
	}
	return r
}

func jobRows(s *suite.Suite) []Job {
	rows := make([]Job, 0, len(suite.Jobs()))
	for _, job := range suite.Jobs() {
		rows = append(rows, Job{Job: string(job), Algorithm: strings.Join(s.Algorithms(job), "+")})
	}
	return rows
}

func acceptedRows(s *suite.Suite) []Accepted {
	rows := make([]Accepted, 0, len(s.StillAccepted))
	for _, entry := range s.StillAccepted {
		rows = append(rows, Accepted{
			Job: string(entry.Job), Algorithm: entry.Algorithm, EndDate: entry.EndDate.Format(time.DateOnly),
		})
	}
	return rows
}

func vendorRows(in Inputs) []VendorScheme {
	rows := make([]VendorScheme, 0, len(in.Vendor))
	for _, scheme := range in.Vendor {
		used := in.VendorInUse != nil && in.VendorInUse(scheme.Name)
		rows = append(rows, VendorScheme{Name: scheme.Name, Algorithm: scheme.Algorithm, Kind: scheme.Kind, InUse: used})
	}
	return rows
}

var (
	versionText = regexp.MustCompile(`^TLS ([0-9]\.[0-9])$`)
	badDestRune = regexp.MustCompile(`[^A-Za-z0-9._:-]`)
	exchangeBad = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

// connectionRows shows each agreement as the connection reported it. A destination with no agreement yet has no
// row, so the list says "no agreement yet" by being empty; nothing is filled in from what the suite wants.
func connectionRows(agreements []transit.Agreement) []Connection {
	rows := make([]Connection, 0, len(agreements))
	for _, a := range agreements {
		found := versionText.FindStringSubmatch(a.TLSVersion)
		if found == nil {
			continue
		}
		class := string(transit.ClassVendor)
		if a.Class == transit.ClassBaori {
			class = string(transit.ClassBaori)
		}
		exchange := exchangeBad.ReplaceAllString(a.KeyExchange, "-")
		if exchange == "" {
			exchange = notRecorded
		}
		rows = append(rows, Connection{
			Destination: destination(a.Destination), Class: class, TLSVersion: found[1],
			KeyExchange: exchange[:min(len(exchange), 64)], PostQuantum: a.PostQuantum, ObservedAt: a.At.UTC(),
		})
	}
	slices.SortFunc(rows, func(a, b Connection) int {
		return strings.Compare(a.Class+"/"+a.Destination, b.Class+"/"+b.Destination)
	})
	return rows
}

// destination keeps a host and port, and writes anything else (a scheme's slashes, brackets) as a dash.
func destination(raw string) string {
	cleaned := badDestRune.ReplaceAllString(raw, "-")
	if cleaned == "" {
		return "unknown"
	}
	return cleaned[:min(len(cleaned), 255)]
}

func purposes() []keystore.Purpose {
	return []keystore.Purpose{
		keystore.PurposeServerSigning, keystore.PurposeMemorySeal, keystore.PurposeLinkSeal, keystore.PurposeHeldSeal,
	}
}

// period is how long a key of this purpose lives before it is due to change; zero means no schedule.
func period(s *suite.Suite, p keystore.Purpose) time.Duration {
	if p == keystore.PurposeServerSigning {
		return s.Rotation.ServerKey
	}
	if p == keystore.PurposeMemorySeal {
		return s.Rotation.MemoryKey
	}
	return 0
}

// keyRows lists every key by id and dates. The current key of a purpose and algorithm gets its next change due; it
// is overdue when that time has passed.
func keyRows(ctx context.Context, in Inputs, now time.Time) ([]Key, error) {
	rows := []Key{}
	if in.Store == nil {
		return rows, nil
	}
	for _, purpose := range purposes() {
		entries, err := in.Store.List(ctx, purpose)
		if err != nil {
			return nil, fmt.Errorf("the crypto report could not list the %s keys: %w", purpose, err)
		}
		current, err := in.Store.Current(ctx, purpose, now)
		if err != nil && !errors.Is(err, cryptojob.ErrKeyNotFound) {
			return nil, fmt.Errorf("the crypto report could not find the current %s key: %w", purpose, err)
		}
		isCurrent := map[string]bool{}
		for _, key := range current {
			isCurrent[string(key.ID)] = true
		}
		for _, entry := range entries {
			row := Key{
				Purpose: string(purpose), KeyID: string(entry.ID), Algorithm: entry.Algorithm,
				Generation: entry.Generation, ValidFrom: entry.ValidFrom.UTC(),
				AnnounceAt: utc(entry.AnnounceAt), ValidTo: utc(entry.ValidTo),
			}
			if every := period(in.Suite, purpose); isCurrent[string(entry.ID)] && every > 0 {
				due := entry.ValidFrom.UTC().Add(every)
				row.NextChangeDue = &due
				row.Overdue = now.After(due)
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
