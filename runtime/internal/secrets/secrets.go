// Package secrets reads every secret the guard uses through one reader, by name: from a folder with one file per name
// first, then from the environment. Each value is cached for 5 minutes on the clock it is given, so a rotation takes
// effect within that time with no restart and no redeploy. A value is never logged, put in an error or audited; the
// audit says which name was read, from where and when, and when a value changed.
package secrets

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Cache is how long a value read is used before it is read again, and how long a value kept after its source stopped
// answering is still used.
const Cache = 5 * time.Minute

// DirEnv is the variable that names the secrets folder when --secrets does not.
const DirEnv = "BAORI_SECRETS_DIR"

// The errors a read reports; match them with errors.Is.
var (
	// ErrName marks a name the pattern refuses, such as one holding a path.
	ErrName = errors.New("the secret name is refused")
	// ErrMissing marks a name no source holds.
	ErrMissing = errors.New("the secret is not set")
	// ErrGone marks a name whose source stopped answering more than one cache period ago.
	ErrGone = errors.New("the secret can no longer be read")
)

// namePattern is an environment variable name: a letter or underscore, then letters, digits and underscores.
var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

// Reader reads secrets by name through its sources in order, caching each for Cache.
type Reader struct {
	sources []Source
	now     func() time.Time
	audit   *slog.Logger
	mu      sync.Mutex
	held    map[string]held
	// seen is every value read in this process, a rotated one included, so Values still withholds an old value.
	seen map[string]struct{}
}

type held struct {
	value string
	// until is when the value is read again; lastGood is when it was last read.
	until    time.Time
	lastGood time.Time
}

// New gives a reader over the sources, the first that holds a name winning, on the clock, auditing to the logger.
func New(now func() time.Time, audit *slog.Logger, sources ...Source) *Reader {
	return &Reader{sources: sources, now: now, audit: audit, held: map[string]held{}, seen: map[string]struct{}{}}
}

// Get gives a secret's value. Many callers at once read the source once: the reader holds its lock while it reads.
func (r *Reader) Get(name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", fmt.Errorf("%w: %q is not a name of letters, digits and underscores", ErrName, name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	kept, found := r.held[name]
	if found && now.Before(kept.until) {
		return kept.value, nil
	}
	value, where, err := r.read(name)
	if err == nil {
		r.keep(name, kept, found, value, where, now)
		return value, nil
	}
	if !found {
		return "", err
	}
	r.audit.Error("a secret read failed", slog.String("name", name), slog.Time("at", now), slog.Any("error", err))
	if now.Before(kept.lastGood.Add(2 * Cache)) {
		return kept.value, nil
	}
	return "", fmt.Errorf("%w: %s was last read at %s: %w", ErrGone, name, kept.lastGood.Format(time.RFC3339), err)
}

func (r *Reader) keep(name string, kept held, found bool, value, where string, now time.Time) {
	if found && kept.value != value {
		r.audit.Info("a secret changed", slog.String("name", name), slog.Time("at", now))
	}
	r.audit.Info("a secret was read", slog.String("name", name), slog.String("from", where), slog.Time("at", now))
	r.held[name] = held{value: value, until: now.Add(Cache), lastGood: now}
	r.seen[value] = struct{}{}
}

// Values gives every value this reader has read, a rotated one included, sorted, so a writer can withhold each one
// before anything reaches a file a person or a model reads.
func (r *Reader) Values() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.seen))
}

// read asks each source in order. A source that holds the name decides: its value, or its failure.
func (r *Reader) read(name string) (string, string, error) {
	looked := make([]string, 0, len(r.sources))
	for _, source := range r.sources {
		value, holds, err := source.Read(name)
		if err != nil {
			return "", "", fmt.Errorf("the secret %s: %w", name, err)
		}
		if holds {
			return value, source.Where(name), nil
		}
		looked = append(looked, source.Where(name))
	}
	return "", "", fmt.Errorf("%w: %s is in none of %s", ErrMissing, name, strings.Join(looked, " and "))
}

// Env gives a secret as the func(string) string every reader of the environment takes: its value, or nothing when it
// cannot be read, the failure audited by name.
func (r *Reader) Env(name string) string {
	value, _ := r.Get(name)
	return value
}
