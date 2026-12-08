package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The records kept beside the policies: one break glass record per use, named after the policy it installed, and the
// audit log of the chain as JSON lines.
const (
	glassSuffix = ".break-glass.json"
	auditName   = "audit.jsonl"
)

// glassRecord is what the store keeps of one break glass: when it ran, the policy it installed, until when
// production is refused, and how many devices of the old policy were warned. It holds no key, label or person.
type glassRecord struct {
	At           time.Time `json:"at"`
	Digest       string    `json:"digest"`
	BlockedUntil time.Time `json:"blocked_until"`
	Warned       int       `json:"warned"`
}

// RecordGlass writes the record of one break glass beside the policy it installed, write-once.
func (s *Store) RecordGlass(glass Glass, at time.Time) error {
	record := glassRecord{
		At: at.UTC(), Digest: glass.Signed.Digest, BlockedUntil: glass.BlockedUntil.UTC(), Warned: len(glass.Warned),
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encoding the break glass record: %w", err)
	}
	return writeOnce(filepath.Join(s.dir, nameOf(glass.Policy.Sequence, glass.Signed.Digest)+glassSuffix), raw)
}

// HeldUntil is the latest instant any break glass refuses production until, and the zero time when break glass never
// ran.
func (s *Store) HeldUntil() (time.Time, error) {
	last, ok, err := s.LastGlass()
	if err != nil || !ok {
		return time.Time{}, err
	}
	return last.BlockedUntil, nil
}

// GlassWarning is the last break glass as observed state reports it, so Egret and the band warn every device of the
// policy it replaced: when it ran, the policy it installed, until when production is refused and how many devices
// of the old policy no longer sign. It holds no key, label or person.
type GlassWarning struct {
	At           time.Time
	Digest       string
	BlockedUntil time.Time
	Warned       int
}

// LastGlass is the break glass whose hold ends last, and false when break glass never ran on this server.
func (s *Store) LastGlass() (GlassWarning, bool, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return GlassWarning{}, false, fmt.Errorf("listing the policy folder: %w", err)
	}
	var last glassRecord
	found := false
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), glassSuffix) {
			continue
		}
		record, err := s.readGlass(entry.Name())
		if err != nil {
			return GlassWarning{}, false, err
		}
		if !found || record.BlockedUntil.After(last.BlockedUntil) {
			last, found = record, true
		}
	}
	return GlassWarning(last), found, nil
}

func (s *Store) readGlass(name string) (glassRecord, error) {
	raw, err := s.readFile(name)
	if err != nil {
		return glassRecord{}, fmt.Errorf("reading the break glass record %s: %w", name, err)
	}
	var record glassRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return glassRecord{}, fmt.Errorf("the break glass record %s does not read; restore it from a backup: %w",
			name, err)
	}
	return record, nil
}

// OpenAudit opens the chain's audit log beside the policies for appending, so a chain.AuditLog writes to it. The
// caller closes it.
func (s *Store) OpenAudit() (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(s.dir, auditName), os.O_WRONLY|os.O_CREATE|os.O_APPEND, fileMode)
	if err != nil {
		return nil, fmt.Errorf("opening the audit log: %w", err)
	}
	return file, nil
}

// SummaryOf is the observed summary of one accepted policy: its digest, its sequence and how many keys, people, CI
// identities and reach entries of each kind it holds. It carries numbers alone, never a key, a person, an address, a
// domain or a host. With no people store it knows no people document, so ReachPeople is 0; SummaryWith counts them.
func SummaryOf(signed chain.Signed) (*egret.PolicySummary, error) {
	return SummaryWith(context.Background(), signed, nil)
}

// SummaryWith is SummaryOf with ReachPeople counted from the people document each environment's reach names, as the
// people store holds it. ExpiresAt is the policy's expires_at, when it stops holding; one that does not read as a time
// is left out, never guessed.
func SummaryWith(ctx context.Context, signed chain.Signed, people seams.PeopleStore) (*egret.PolicySummary, error) {
	var policy contract.TrustPolicy
	if err := jsonPolicy(signed.Payload, &policy); err != nil {
		return nil, err
	}
	counts := egret.PolicyCounts{
		Keys: len(policy.Keys), People: StrictPeopleOf(policy), CIIdentities: len(policy.CIIdentities),
		Environments: len(policy.Environments),
	}
	for _, environment := range policy.Environments {
		reach := environment.Reach
		counts.ReachPeople += ReachPeopleOf(ctx, reach, people)
		counts.ReachDomains += len(reach.Domains)
		counts.ReachSystems += len(reach.Systems)
	}
	summary := &egret.PolicySummary{Digest: signed.Digest, Sequence: policy.Sequence, Counts: counts}
	if expires, err := instant(policy.ExpiresAt); err == nil && expires.Unix() > 0 {
		summary.ExpiresAt = expires.UTC().Unix()
	}
	return summary, nil
}

// StrictPeopleOf counts the distinct people who hold a strict presence key of a policy, the keys that can approve a
// release. A key with no presence, or one of test scope alone, counts no one, and a person with several such keys
// counts once. Person ids that differ only by case are one person.
func StrictPeopleOf(policy contract.TrustPolicy) int {
	people := map[string]bool{}
	for _, key := range policy.Keys {
		if key.Presence && slices.Contains(key.Scope, chain.ScopeStrict) {
			people[strings.ToUpper(key.Person)] = true
		}
	}
	return len(people)
}

// ReachPeopleOf counts the people of the people document a reach names, as the people store holds it. No store, a
// document the store does not hold and one it cannot read each count none, so a count never guesses.
func ReachPeopleOf(
	ctx context.Context, reach contract.TrustPolicyEnvironmentsValueReach, people seams.PeopleStore,
) int {
	if people == nil || reach.PeopleDocument == "" {
		return 0
	}
	doc, err := people.Get(ctx, string(reach.PeopleDocument))
	if err != nil {
		return 0
	}
	return len(doc.People)
}

// Observed is the observed summary of the policy in force with its alarms at the clock's time: whether it has expired
// and the last break glass, as observe.Observer.Policy asks for it. Alarms that do not read are logged by their error
// alone and left out; the summary stays.
func (s *Store) Observed(clock func() time.Time) func(context.Context) *egret.PolicySummary {
	return s.ObservedWith(clock, nil)
}

// ObservedWith is Observed with the reach people counted from the people documents the people store holds.
func (s *Store) ObservedWith(
	clock func() time.Time, people seams.PeopleStore,
) func(context.Context) *egret.PolicySummary {
	return func(ctx context.Context) *egret.PolicySummary {
		summary := s.summaryWith(ctx, people)
		if summary == nil {
			return nil
		}
		alarm, err := s.Alarm(clock())
		if err != nil {
			slog.WarnContext(ctx, "the trust policy alarms do not read for observed state", "error", err)
			return summary
		}
		summary.Expired = alarm.Expired
		if glass := alarm.Glass; glass != nil {
			summary.BreakGlass = &egret.BreakGlassWarning{
				At: glass.At.Unix(), Digest: glass.Digest, BlockedUntil: glass.BlockedUntil.Unix(), Warned: glass.Warned,
			}
		}
		return summary
	}
}

// Summary is the observed summary of the policy in force, as observe.Observer.Policy asks for it; nil leaves the part
// out before the first policy. A store that does not read is logged by its error alone and also leaves it out.
func (s *Store) Summary(ctx context.Context) *egret.PolicySummary {
	return s.summaryWith(ctx, nil)
}

func (s *Store) summaryWith(ctx context.Context, people seams.PeopleStore) *egret.PolicySummary {
	current, ok, err := s.Current()
	if err == nil && ok {
		summary, err := SummaryWith(ctx, current, people)
		if err == nil {
			return summary
		}
		slog.WarnContext(ctx, "the trust policy in force does not read for observed state", "error", err)
		return nil
	}
	if err != nil {
		slog.WarnContext(ctx, "the policy store does not read for observed state", "error", err)
	}
	return nil
}
