// Package peers carries calls between agents: runtime to runtime over HTTPS, signed both ways, checked against the
// who-may-call-whom calls of the customer-signed trust policy, and landed on the callee's front door. The calls come
// only from the policy feed the guard re-verified (FR-13, HT-6): the guard hands them to the list with Set, and when
// the feed is missing, unreadable, unsigned or older it takes them away with Close. A runtime holding no calls refuses
// every call. Each call names the caller's key (caller_key, the base64 DER SPKI of its guard key), so a person signs
// which key may call, and a breached host cannot add a caller without a person's signature.
package peers

import (
	"encoding/base64"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// The refusals of the list.
var (
	ErrNoList    = errors.New("this runtime holds no verified who-may-call-whom list, so it refuses every call")
	ErrNotListed = errors.New("the caller is not on the who-may-call-whom list for this entry")
	// ErrNotCalling is the caller's own refusal: the list does not let this runtime call that entry of that callee.
	ErrNotCalling = errors.New("the who-may-call-whom list does not let this runtime call that entry of that callee")
	ErrOlder      = errors.New("the who-may-call-whom list is not newer than the one already held")
)

// ListConfig names the environment of this runtime.
type ListConfig struct {
	Environment string
	// Feed, when set, gives the calls of the verified policy feed as the guard holds it now, with the policy's sequence,
	// and false when the feed is closed. The list reads it before it decides a call, so a feed that went missing,
	// unreadable or older closes the list at once.
	Feed func() ([]contract.TrustPolicyCallsItem, int64, bool)
	// Logger is told when the calls are taken or taken away. Nil logs to the default logger.
	Logger *slog.Logger
}

type grant struct {
	caller  string
	callee  string
	entries []string
	key     cryptojob.PublicKey
}

// List is the who-may-call-whom list this runtime holds from the verified policy feed. The zero list refuses every
// call.
type List struct {
	config ListConfig
	mu     sync.RWMutex
	seq    int64
	grants []grant
	held   bool
}

// NewList returns the list over its config, holding no calls until the feed gives some.
func NewList(config ListConfig) (*List, error) {
	if config.Environment == "" {
		return nil, errors.New("peers: a list needs this runtime's environment")
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	return &List{config: config}, nil
}

// Set takes the calls of a trust policy the guard verified, at the policy's sequence. A sequence below the one held is
// refused with ErrOlder; the same sequence again changes nothing. A call whose caller_key is not a P-256 key admits
// nothing.
func (l *List) Set(calls []contract.TrustPolicyCallsItem, sequence int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if sequence < l.seq {
		return ErrOlder
	}
	grants := make([]grant, 0, len(calls))
	for _, call := range calls {
		key, ok := CallerKey(call.CallerKey)
		if !ok {
			l.config.Logger.Warn("a call of the trust policy names a caller key that is not a P-256 key; it admits "+
				"nothing", "caller", call.CallerEnvironment, "callee", call.CalleeEnvironment)
			continue
		}
		grants = append(grants, grant{
			caller: call.CallerEnvironment, callee: call.CalleeEnvironment, entries: names(call.Entries), key: key,
		})
	}
	l.grants, l.seq, l.held = grants, sequence, true
	return nil
}

// Close takes every call away, so the runtime refuses every call until the feed verifies again. The highest sequence
// seen is kept, so a feed older than it is refused after a close as before.
func (l *List) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held {
		l.config.Logger.Warn("the who-may-call-whom list is closed, so every call is refused until the policy feed " +
			"verifies again")
	}
	l.grants, l.held = nil, false
}

// pull takes the calls the feed holds now, or closes the list when the feed is closed or older than the list.
func (l *List) pull() {
	if l.config.Feed == nil {
		return
	}
	calls, sequence, ok := l.config.Feed()
	if !ok || l.Set(calls, sequence) != nil {
		l.Close()
	}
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
func (l *List) Allow(caller, entry string) (cryptojob.PublicKeys, error) {
	l.pull()
	l.mu.RLock()
	defer l.mu.RUnlock()
	if !l.held {
		return nil, ErrNoList
	}
	for _, g := range l.grants {
		if g.caller != caller || g.callee != l.config.Environment || !slices.Contains(g.entries, EntryName(entry)) {
			continue
		}
		return single{g.key}, nil
	}
	return nil, ErrNotListed
}

// MayCall says whether the list lets this runtime call the entry on the callee, the caller's own check before a call
// leaves: a callee or entry not on the list is refused before anything is sent.
func (l *List) MayCall(callee, entry string) error {
	l.pull()
	l.mu.RLock()
	defer l.mu.RUnlock()
	if !l.held {
		return ErrNoList
	}
	for _, g := range l.grants {
		if g.caller == l.config.Environment && g.callee == callee && slices.Contains(g.entries, EntryName(entry)) {
			return nil
		}
	}
	return ErrNotCalling
}

// KeyOf gives the key the policy names for an environment as a caller, which a caller checks a reply from it against:
// a callee that answers lists its own key in a call of its own, which may name no entry.
func (l *List) KeyOf(environment string) (cryptojob.PublicKeys, bool) {
	l.pull()
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, g := range l.grants {
		if g.caller == environment {
			return single{g.key}, true
		}
	}
	return nil, false
}

// Seq is the highest policy sequence the list has taken, zero when it has taken none.
func (l *List) Seq() int64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.seq
}

// single is the one key a list line names, found by its key id and by no other, so a request naming any other key id
// is refused and no other key is ever tried.
type single struct{ key cryptojob.PublicKey }

// ByID gives the key when id is the key's own id.
func (s single) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) {
	return s.key, id == s.key.ID
}

// CallerKey reads a caller_key of the trust policy: the base64 of a P-256 public key in its DER SPKI form.
func CallerKey(encoded string) (cryptojob.PublicKey, bool) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return cryptojob.PublicKey{}, false
	}
	key, err := cryptojob.ParsePublic(cryptojob.AlgECDSAP256, der, "")
	return key, err == nil
}
