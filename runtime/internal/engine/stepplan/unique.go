package stepplan

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// unknownRetries is how many attempts a write gets at least when the provider supports a same-id retry.
const unknownRetries = 2

// UniqueKey gives the key a write's unique rule claims, read from the context, and the sentence a second claim of it
// says. On fakes the sentence also teaches how the rule is kept and reset.
func UniqueKey(s *plan.Step, path string, lookup func(string) (any, bool), fakes bool) ([]string, string, error) {
	var key []string
	names := make([]string, 0, len(s.Unique))
	fields := make([]string, 0, len(s.Unique))
	for _, read := range s.Unique {
		value, found := lookup(read)
		if !found {
			return nil, "", fmt.Errorf("step %s needs %s for its unique rule, and the context has none", path, read)
		}
		key = append(key, read+"="+fmt.Sprint(value))
		names = append(names, uniqueName(read)+" "+fmt.Sprint(value))
		fields = append(fields, uniqueName(read))
	}
	said := "already done once for " + strings.Join(names, " and ")
	if !fakes {
		return key, said, nil
	}
	teach := "the unique rule on %s allows one for each %s, and the store keeps it across a restart, " +
		"so removing storage/baori.db resets it on fakes"
	return key, said + ": " + fmt.Sprintf(teach, s.Tool, strings.Join(fields, " and ")), nil
}

func uniqueName(path string) string {
	parts := strings.Split(path, ".")
	if parts[0] == "input" {
		return parts[len(parts)-1]
	}
	return parts[0]
}

// SameIDRetry tells whether a write sent with no answer may be sent again under the same id: the provider declares it
// keeps an id for a while, the first send is that recent, and the write has attempts left.
func SameIDRetry(s *plan.Step, age time.Duration, attempt int) bool {
	declared := s.Idempotency
	if declared == nil || !declared.Supported || declared.Retention.IsZero() {
		return false
	}
	return age <= declared.Retention.Value && attempt < max(Tries(s), unknownRetries)
}

// StatedInLive reads a write's stated failure as no usable answer in live mode. On fakes a denial proves only that the
// denied call sent nothing (FR-25); where real money moves the worker's word that a write failed is not trusted to
// mean nothing happened, so it opens no fallback (D-01M6ZG8MD50Q3PWAVC1TGY0092).
func StatedInLive(live bool, err error) error {
	var stated *wire.CallError
	if !live || !errors.As(err, &stated) {
		return err
	}
	return fmt.Errorf("%w: in live mode a write's stated failure is not trusted to mean nothing was sent: %s",
		wire.ErrNoAnswer, stated.Message)
}
