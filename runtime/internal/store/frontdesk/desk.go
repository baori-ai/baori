// Package frontdesk is the front desk: a small store of short-lived items that must not wake the run database.
// Two rules hold for every item. It is never the only copy for long: a note in is moved into the run database and
// removed, a card out is copied from it and replaceable, and the run database wins on disagreement. And every item
// expires: a reader never sees an expired item. Memory and knowledge are never kept here, not even as read copies, so
// every item has one of a closed list of kinds. On one server the desk is a table in the same store; a second backend
// (DynamoDB, Phase E) passes the same conformance suite.
package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// MaxValue is the largest item value the desk keeps, in bytes, well under the 400 KB item limit of DynamoDB.
const MaxValue = 64 << 10

// Outcome is what a put answers.
type Outcome string

const (
	// Written says the item is kept.
	Written Outcome = "written"
	// Exists says an only-if-absent put found a live item under the key and wrote nothing.
	Exists Outcome = "exists"
)

// ErrRefused marks an item the desk will not keep: no tenant, a kind off the list, no expiry, or a value over the cap.
var ErrRefused = errors.New("the front desk refuses the item")

// ErrUnreachable marks a desk that could not be read or written; a caller fails closed on it.
var ErrUnreachable = errors.New("the front desk could not be reached")

// Key names one item: its tenant, its kind and its name. The tenant is part of every scope, so one tenant can never
// read or claim another's item under the same name.
type Key struct {
	Tenant string
	Kind   Kind
	Name   string
}

// Scope is the key's tenant under its kind, the first half of where a backend keeps it. A kind holds no colon, so the
// scope is never ambiguous.
func (k Key) Scope() string {
	return string(k.Kind) + ":" + k.Tenant
}

// Item is one item on the desk. Count is the number an increment keeps; a put keeps zero.
type Item struct {
	Key       Key
	Value     json.RawMessage
	Count     int64
	ExpiresAt time.Time
}

// Put is one write: the item, and whether it is written only when no live item holds the key.
type Put struct {
	Item         Item
	OnlyIfAbsent bool
}

// Match is what a compare-and-set expects to find under its key: a live item with exactly this value and expiry.
type Match struct {
	Value     json.RawMessage
	ExpiresAt time.Time
}

// Desk is the front desk. Get answers nothing for an item at or past its expiry; an expired item counts as absent for
// an only-if-absent put and restarts an increment. Every backend gives the same answers for the same calls.
type Desk interface {
	Put(ctx context.Context, put Put) (Outcome, error)
	Get(ctx context.Context, key Key) (Item, bool, error)
	Delete(ctx context.Context, key Key) error
	Increment(ctx context.Context, key Key, by int64, expiresAt time.Time) (int64, error)
	// Swap is the compare-and-set: only while a live item under the key holds exactly the value and expiry of was, it
	// replaces that item with next, or deletes it when next is nil, in one atomic step. It says whether it changed it.
	Swap(ctx context.Context, key Key, was Match, next *Item) (bool, error)
}

// CheckSwap refuses a swap the desk will not keep, before anything is written.
func CheckSwap(key Key, next *Item) error {
	if next == nil {
		return Check(key)
	}
	return CheckPut(Put{Item: Item{Key: key, Value: next.Value, ExpiresAt: next.ExpiresAt}})
}

// Check refuses a key with no tenant, a kind off the list or no name, before any backend is called, so no item is ever
// kept under an empty tenant where two tenants' items under one name would meet.
func Check(key Key) error {
	if key.Tenant == "" {
		return fmt.Errorf("%w: an item needs a tenant", ErrRefused)
	}
	if !key.Kind.Known() {
		return fmt.Errorf("%w: the kind %q is not one the front desk keeps", ErrRefused, key.Kind)
	}
	if key.Name == "" {
		return fmt.Errorf("%w: an item needs a name", ErrRefused)
	}
	return nil
}

// CheckPut refuses a put the desk will not keep, before anything is written: a kind off the list, no expiry, or a
// value over MaxValue.
func CheckPut(put Put) error {
	if err := Check(put.Item.Key); err != nil {
		return err
	}
	return checkExpiry(put.Item.ExpiresAt, len(put.Item.Value))
}

// CheckIncrement refuses an increment the desk will not keep.
func CheckIncrement(key Key, expiresAt time.Time) error {
	if err := Check(key); err != nil {
		return err
	}
	return checkExpiry(expiresAt, 0)
}

func checkExpiry(expiresAt time.Time, size int) error {
	if expiresAt.IsZero() {
		return fmt.Errorf("%w: every item expires, and this one has no expiry", ErrRefused)
	}
	if size > MaxValue {
		return fmt.Errorf("%w: the value is %d bytes, over the %d byte cap", ErrRefused, size, MaxValue)
	}
	return nil
}

// Live says whether an item that expires at expiresAt is still live at now.
func Live(expiresAt, now time.Time) bool {
	return now.Before(expiresAt)
}
