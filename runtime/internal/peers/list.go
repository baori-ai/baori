// Package peers carries calls between agents: runtime to runtime over HTTPS, signed both ways, checked against the
// who-may-call-whom list Egret signs with its document key, and landed on the callee's front door. The list is verified
// once per version and kept on disk, so calls work with Egret down, and a runtime holding no verified list refuses
// every call.
package peers

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// ContractVersion is the contract_version every list carries.
const ContractVersion = "1"

// The refusals of the list.
var (
	ErrNoList    = errors.New("this runtime holds no verified who-may-call-whom list, so it refuses every call")
	ErrNotListed = errors.New("the caller is not on the who-may-call-whom list for this entry")
	// ErrNotCalling is the caller's own refusal: the list does not let this runtime call that entry of that callee.
	ErrNotCalling = errors.New("the who-may-call-whom list does not let this runtime call that entry of that callee")
	ErrOlder      = errors.New("the who-may-call-whom list is not newer than the one already verified")
	ErrBadList    = errors.New("the who-may-call-whom list does not verify")
)

// Entry is one line of the list: which caller, by its environment and its P-256 public key, may call which entries of
// which callee.
type Entry struct {
	CallerEnvironment string          `json:"caller_environment"`
	CallerKey         json.RawMessage `json:"caller_key"`
	CalleeEnvironment string          `json:"callee_environment"`
	Entries           []string        `json:"entries"`
}

// Document is the signed payload of the list, as calls-list.json shapes it. The window claims are optional, as on the
// other signed documents.
type Document struct {
	Issuer          string  `json:"iss"`
	Seq             int64   `json:"seq"`
	IssuedAt        int64   `json:"iat"`
	Expires         int64   `json:"exp,omitempty"`
	NotBefore       int64   `json:"nbf,omitempty"`
	Entries         []Entry `json:"entries"`
	ContractVersion string  `json:"contract_version"`
}

// Store keeps the last verified list, so a restart with Egret down still serves calls.
type Store interface {
	Load() (string, error)
	Save(token string) error
}

// ListConfig names the Egret document keys the list is checked against, the issuer it must name, the environment of
// this runtime and where the last verified list is kept.
type ListConfig struct {
	Keys        signing.KeyLookup
	Issuer      string
	Environment string
	Store       Store
	// Logger is told when the kept list cannot be read or does not verify. Nil logs to the default logger.
	Logger *slog.Logger
}

type grant struct {
	key     *ecdsa.PublicKey
	caller  string
	callee  string
	entries []string
}

// List is the who-may-call-whom list this runtime last verified. The zero list refuses every call.
type List struct {
	config   ListConfig
	mu       sync.RWMutex
	digest   [32]byte
	seq      int64
	grants   []grant
	verified int
}

// NewList returns the list over its config and reads the last verified list from the store. A stored list that cannot
// be read or does not verify is logged and left out, so the runtime refuses every call until Egret delivers one.
func NewList(config ListConfig) (*List, error) {
	if config.Keys == nil || config.Environment == "" || config.Store == nil {
		return nil, errors.New("peers: a list needs the Egret keys, this runtime's environment and a store")
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	list := &List{config: config}
	token, err := config.Store.Load()
	if err == nil && token != "" {
		err = list.take(token, time.Time{})
	}
	if err != nil {
		config.Logger.Warn("the kept who-may-call-whom list was not taken, so every call is refused until one verifies",
			slog.Any("error", err))
	}
	return list, nil
}

// Offer takes a list Egret delivered. The same list again costs nothing; a new one is verified once, must be newer
// than the one held, and is saved before it is used.
func (l *List) Offer(token string, now time.Time) error {
	if l.same(token) {
		return nil
	}
	if err := l.take(token, now); err != nil {
		return err
	}
	return l.config.Store.Save(token)
}

// Refresh asks Egret for the list and offers it. When Egret cannot be reached the last verified list stays.
func (l *List) Refresh(fetch func() (string, error), now time.Time) error {
	token, err := fetch()
	if err != nil {
		return err
	}
	return l.Offer(token, now)
}

func (l *List) same(token string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.grants != nil && l.digest == sha256.Sum256([]byte(token))
}

func (l *List) take(token string, now time.Time) error {
	payload, _, err := signing.VerifyJWT(token, l.config.Keys)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.verified++
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadList, err)
	}
	doc, grants, err := l.read(payload, now)
	if err != nil {
		return err
	}
	if l.grants != nil && doc.Seq <= l.seq {
		return ErrOlder
	}
	l.digest, l.seq, l.grants = sha256.Sum256([]byte(token)), doc.Seq, grants
	return nil
}

func (l *List) read(payload []byte, now time.Time) (Document, []grant, error) {
	var doc Document
	if json.Unmarshal(payload, &doc) != nil || !l.valid(doc, now) {
		return Document{}, nil, ErrBadList
	}
	grants := make([]grant, 0, len(doc.Entries))
	for _, entry := range doc.Entries {
		key, err := parseKey(entry.CallerKey)
		if err != nil || entry.CallerEnvironment == "" || entry.CalleeEnvironment == "" {
			return Document{}, nil, ErrBadList
		}
		grants = append(grants, grant{
			key: key, caller: entry.CallerEnvironment, callee: entry.CalleeEnvironment, entries: names(entry.Entries),
		})
	}
	return doc, grants, nil
}

func (l *List) valid(doc Document, now time.Time) bool {
	return doc.ContractVersion == ContractVersion && doc.Seq > 0 &&
		(l.config.Issuer == "" || doc.Issuer == l.config.Issuer) && inWindow(doc, now)
}

func inWindow(doc Document, now time.Time) bool {
	if now.IsZero() || doc.Expires == 0 {
		return true
	}
	return signing.Window{Expires: doc.Expires, NotBefore: doc.NotBefore}.Within(now)
}

func names(entries []string) []string {
	cleaned := make([]string, 0, len(entries))
	for _, name := range entries {
		cleaned = append(cleaned, EntryName(name))
	}
	return cleaned
}

// EntryName is an entry as the list and the calls name it: its http address without the leading slash.
func EntryName(name string) string {
	return strings.Trim(name, "/")
}

// Allow gives the key a caller signs with, when the list lets that caller environment call the entry on this runtime.
func (l *List) Allow(caller, entry string) (*ecdsa.PublicKey, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.grants == nil {
		return nil, ErrNoList
	}
	for _, g := range l.grants {
		if g.caller == caller && g.callee == l.config.Environment && slices.Contains(g.entries, EntryName(entry)) {
			return g.key, nil
		}
	}
	return nil, ErrNotListed
}

// MayCall says whether the list lets this runtime call the entry on the callee, the caller's own check before a call
// leaves: a callee or entry not on the list is refused before anything is sent.
func (l *List) MayCall(callee, entry string) error {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.grants == nil {
		return ErrNoList
	}
	for _, g := range l.grants {
		if g.caller == l.config.Environment && g.callee == callee && slices.Contains(g.entries, EntryName(entry)) {
			return nil
		}
	}
	return ErrNotCalling
}

// KeyOf gives the key the list names for an environment as a caller, which a caller checks a reply from it against.
func (l *List) KeyOf(environment string) (*ecdsa.PublicKey, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, g := range l.grants {
		if g.caller == environment {
			return g.key, true
		}
	}
	return nil, false
}

// Seq is the sequence number of the list held, zero when none is.
func (l *List) Seq() int64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.seq
}

func parseKey(raw json.RawMessage) (*ecdsa.PublicKey, error) {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return nil, ErrBadList
	}
	fields["kid"] = "caller"
	set, _ := json.Marshal(map[string]any{"keys": []any{fields}})
	keys, err := signing.ParseKeys(set)
	if err != nil {
		return nil, ErrBadList
	}
	key, ok := keys["caller"].Public.(*ecdsa.PublicKey)
	if !ok {
		return nil, ErrBadList
	}
	return key, nil
}
