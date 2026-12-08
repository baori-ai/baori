// Package fake is the memory driver of fakes mode: simple storage that lives for one dev session, so pressing Play
// twice shows a subject remembered, and nothing reaches a real store. It is not durable.
package fake

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Name is the driver name the fake declares, and the store memory events name.
const Name = "fake"

// Driver is the session-lived memory driver.
type Driver struct {
	mu      sync.Mutex
	records map[wire.Key]wire.Record
}

// New gives an empty driver.
func New() *Driver {
	return &Driver{records: map[wire.Key]wire.Record{}}
}

// Declare says the fake speaks memory: 1 and keeps nothing past the session.
func (d *Driver) Declare() wire.Declaration {
	return wire.Declaration{Memory: wire.Version, Driver: Name}
}

// Get gives the record of a key.
func (d *Driver) Get(_ context.Context, key wire.Key) (wire.Record, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	record, found := d.records[key]
	return record, found, nil
}

// PutIfVersion stores a record when its version is still the expected one, 0 meaning not yet stored. A put that
// replaces another key removes that record under the same lock, whether it stored or the newer record won.
func (d *Driver) PutIfVersion(_ context.Context, put wire.Put) (wire.PutResult, error) {
	replaces, err := put.CheckReplaces()
	if err != nil {
		return wire.PutResult{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if replaces {
		defer delete(d.records, *put.Replaces)
	}
	current := d.records[put.Key].Version
	if current != put.Expected {
		return wire.PutResult{Outcome: wire.OutcomeConflict, Version: current}, nil
	}
	d.records[put.Key] = wire.Record{Key: put.Key, Version: current + 1, Expires: put.Expires, Body: put.Body}
	return wire.PutResult{Outcome: wire.OutcomeStored, Version: current + 1}, nil
}

// Delete removes one record and says how many it removed.
func (d *Driver) Delete(_ context.Context, key wire.Key) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, found := d.records[key]; !found {
		return 0, nil
	}
	delete(d.records, key)
	return 1, nil
}

// DeleteSubject removes every record about a subject in its tenant.
func (d *Driver) DeleteSubject(_ context.Context, subject wire.Subject) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	removed := 0
	for key := range d.records {
		if about(key, subject) {
			delete(d.records, key)
			removed++
		}
	}
	return removed, nil
}

// ListSubject gives every record about a subject in its tenant.
func (d *Driver) ListSubject(_ context.Context, subject wire.Subject) ([]wire.Record, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var found []wire.Record
	for key, record := range d.records {
		if about(key, subject) {
			found = append(found, record)
		}
	}
	slices.SortFunc(found, func(a, b wire.Record) int { return compareKeys(a.Key, b.Key) })
	return found, nil
}

// ScanExpired gives the keys of a tenant past their date, at most the limit when one is given.
func (d *Driver) ScanExpired(_ context.Context, scan wire.Scan) ([]wire.Key, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var keys []wire.Key
	for key, record := range d.records {
		if key.Tenant == scan.Tenant && record.Expires != nil && record.Expires.Before(scan.Now) {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, compareKeys)
	if scan.Limit > 0 && len(keys) > scan.Limit {
		keys = keys[:scan.Limit]
	}
	return keys, nil
}

// Count says how many records a tenant holds, of one memory when it is named.
func (d *Driver) Count(_ context.Context, of wire.CountOf) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for key := range d.records {
		if key.Tenant == of.Tenant && (of.Memory == "" || key.Memory == of.Memory) {
			n++
		}
	}
	return n, nil
}

// ScanRelock gives one page of a memory and subject kind in a tenant, in digest order after the cursor.
func (d *Driver) ScanRelock(_ context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var found []wire.Record
	for key, record := range d.records {
		if key.Tenant == scan.Tenant && key.Memory == scan.Memory && key.SubjectKind == scan.Kind &&
			key.SubjectDigest > scan.After {
			found = append(found, record)
		}
	}
	slices.SortFunc(found, func(a, b wire.Record) int { return compareKeys(a.Key, b.Key) })
	return wire.PageOf(scan, found[:min(len(found), scan.Bounded()+1)]), nil
}

func about(key wire.Key, subject wire.Subject) bool {
	return key.Tenant == subject.Tenant && key.SubjectKind == subject.SubjectKind &&
		key.SubjectDigest == subject.SubjectDigest
}

func compareKeys(a, b wire.Key) int {
	return cmp.Or(strings.Compare(a.Tenant, b.Tenant), strings.Compare(a.Memory, b.Memory),
		strings.Compare(a.SubjectKind, b.SubjectKind), strings.Compare(a.SubjectDigest, b.SubjectDigest))
}
