// Package auditfeed takes the audit batches Egret delivers on a sync reply (egret.audit.batch.v1) and keeps them in
// the customer's egret_settings.audit_chain, then answers with the signed confirmation the next report carries
// (step 8.3, AC-18, AC-19, AC-20, AC-36).
//
// A batch is stored only whole, in one transaction with its chain check: the contract version, the company, a
// sequence that continues from the last stored one, each previous_hash linking to the hash before it and each hash
// recomputed exactly as Egret's ChainHasher writes it. A repeated batch stores nothing and the same signed
// confirmation goes again. A batch that fails a check stores nothing and the report carries its audit code instead;
// the sync goes on either way. An answer of asleep is Egret's sleep notice: its time is kept as asleep_at, sent in
// every report until an answer that is not asleep clears it. The confirmation names only the last sequence and hash
// actually stored, is kept on disk so a restart sends it again, and is repeated in every report until a later batch
// moves past it. Nothing here deletes or truncates a stored record.
//
// Wiring, for cmd/connector serve (the settings database from egretsettings.Open, nil when unset):
//
//	feed := auditfeed.New(auditfeed.Options{Ledger: settings, Keeper: auditfeed.File{Path: dir + "/audit.json"},
//		Company: env("BAORI_LOCATION_COMPANY"), SchemaVersion: result.Highest, Logf: logf})
//	connector.SetAudit(feed)
package auditfeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
)

// Ledger is where batches are kept. *egretsettings.DB is one.
type Ledger interface {
	Append(ctx context.Context, company string, first, last int64, plan egretsettings.Plan) error
}

// Options are what a feed is built over: the ledger (nil keeps nothing), the keeper of the last answer, the company
// this connector serves (empty takes the company of the kept answer, else of the first batch), the egret_settings
// version applied (0 leaves it out of the report), a log told one plain line per refused batch and the clock the
// sleep notice is timed by (nil is time.Now).
type Options struct {
	Ledger        Ledger
	Keeper        Keeper
	Company       string
	SchemaVersion int
	Logf          func(format string, args ...any)
	Now           func() time.Time
}

// Feed takes the audit batches of each sync reply. It is safe for concurrent use.
type Feed struct {
	o        Options
	mu       sync.Mutex
	answer   *egret.AuditConfirmation
	asleepAt int64
}

var _ egret.AuditSink = (*Feed)(nil)

// Refusal is a batch refused with an audit code; nothing of it was stored.
type Refusal struct{ Code string }

// Error gives the sentence.
func (r Refusal) Error() string { return "the audit batch was refused with " + r.Code }

var ulid = regexp.MustCompile(`^[0-7][0-9a-hjkmnp-tv-z]{25}$`)

// New builds a feed and reads the kept answer and sleep notice, so a restart repeats the last confirmation.
func New(o Options) *Feed {
	if o.Now == nil {
		o.Now = time.Now
	}
	f := &Feed{o: o}
	if o.Keeper != nil {
		kept, err := o.Keeper.Load()
		if err != nil {
			f.say("the kept audit confirmation was not read: %v", err)
		}
		f.answer, f.asleepAt = kept.AuditConfirmation, kept.AsleepAt
	}
	return f
}

// Take checks one batch and stores it whole or not at all. A refused batch sets its audit code as the answer; a
// stored or repeated one sets the signed confirmation of the stored head. A ledger error changes nothing. A batch that
// passes its checks sets the sleep notice when its answer is asleep and clears it when not, with or without a ledger.
func (f *Feed) Take(ctx context.Context, raw json.RawMessage, signer egret.AuditSigner) {
	if f == nil || len(raw) == 0 {
		return
	}
	var batch egret.AuditBatch
	if err := json.Unmarshal(raw, &batch); err != nil {
		f.say("an audit batch Egret sent was not readable: %v", err)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	company := strings.ToLower(batch.Company)
	code := f.precheck(company, batch)
	if code == "" {
		f.notice(batch.Answer == "asleep")
	}
	switch {
	case f.o.Ledger == nil:
	case code != "":
		f.refuse(company, code)
	case batch.Answer == "events" && len(batch.Events) > 0:
		f.store(ctx, company, batch.Events, signer)
	}
}

// notice sets the sleep notice at the first asleep answer, keeping that time while Egret stays asleep, and clears it
// at the first answer that is not asleep; each change is kept on disk.
func (f *Feed) notice(asleep bool) {
	switch {
	case asleep && f.asleepAt == 0:
		f.asleepAt = f.o.Now().Unix()
	case !asleep && f.asleepAt != 0:
		f.asleepAt = 0
	default:
		return
	}
	f.save()
}

// store appends the events past the stored head in one transaction with their chain check, then answers.
func (f *Feed) store(ctx context.Context, company string, events []egret.AuditEvent, signer egret.AuditSigner) {
	var head egretsettings.Head
	first, last := events[0].Sequence, events[len(events)-1].Sequence
	err := f.o.Ledger.Append(ctx, company, first, last, func(h egretsettings.Head, stored map[int64]egretsettings.Stored,
	) ([]egret.AuditEvent, error) {
		fresh, err := plan(company, events, h, stored)
		head = h
		if len(fresh) > 0 {
			head = egretsettings.Head{Sequence: fresh[len(fresh)-1].Sequence, Hash: fresh[len(fresh)-1].Hash}
		}
		return fresh, err
	})
	var refusal Refusal
	switch {
	case errors.As(err, &refusal):
		f.refuse(company, refusal.Code)
	case err != nil:
		f.say("an audit batch was not stored and will come again: %v", err)
	default:
		f.confirm(company, head, signer)
	}
}

// precheck refuses what needs no stored state: the contract version, the company, the size and the sequence run.
func (f *Feed) precheck(company string, batch egret.AuditBatch) string {
	switch {
	case batch.ContractVersion != egret.AuditBatchVersion:
		return "audit-contract-version"
	case !ulid.MatchString(company) || company != f.company(company):
		return "audit-company"
	case len(batch.Events) > asks.MaxAuditEvents:
		return "audit-batch-too-large"
	}
	for i, e := range batch.Events {
		if i > 0 && e.Sequence != batch.Events[i-1].Sequence+1 {
			return "audit-sequence-gap"
		}
	}
	return ""
}

// company is the company this connector serves: the configured one, else the kept answer's, else the batch's own.
func (f *Feed) company(offered string) string {
	if f.o.Company != "" {
		return strings.ToLower(f.o.Company)
	}
	if f.answer != nil {
		return strings.ToLower(f.answer.Company)
	}
	return offered
}

// plan gives the events past the stored head. An event at or below the head must be the one stored there, else the
// batch overlaps; the first new one must follow the head, else there is a gap; each must link to the hash before it
// and hash as Egret hashed it.
func plan(company string, events []egret.AuditEvent, head egretsettings.Head,
	stored map[int64]egretsettings.Stored,
) ([]egret.AuditEvent, error) {
	previous := head.Hash
	if head.Sequence == 0 {
		previous = Genesis(company)
	}
	var fresh []egret.AuditEvent
	for _, e := range events {
		if e.Sequence <= head.Sequence {
			if held, ok := stored[e.Sequence]; !ok || !strings.EqualFold(held.ULID, e.ULID) || held.Hash != e.Hash {
				return nil, Refusal{Code: "audit-sequence-overlap"}
			}
			continue
		}
		if code := follows(company, e, head.Sequence+1, previous, len(fresh) == 0); code != "" {
			return nil, Refusal{Code: code}
		}
		fresh, previous = append(fresh, e), e.Hash
	}
	return fresh, nil
}

// follows checks one new event: the first must carry the sequence after the head, each must link to the hash before
// it and hash as Egret hashed it.
func follows(company string, e egret.AuditEvent, next int64, previous string, first bool) string {
	switch {
	case first && e.Sequence != next:
		return "audit-sequence-gap"
	case e.PreviousHash != previous:
		return "audit-chain-broken"
	case Hash(company, e) != e.Hash:
		return "audit-hash-mismatch"
	}
	return ""
}

// confirm answers with the signed confirmation of the stored head. The kept one is sent again unchanged when it
// already names this head, so a repeated batch gets the same signed bytes.
func (f *Feed) confirm(company string, head egretsettings.Head, signer egret.AuditSigner) {
	if kept := f.answer; kept != nil && kept.Refused == "" && kept.Company == company &&
		kept.LastSequence == head.Sequence && kept.LastHash == head.Hash {
		return
	}
	answer, err := sign(company, head.Sequence, head.Hash, signer)
	if err != nil {
		f.say("the audit confirmation was not signed: %v", err)
		return
	}
	f.keep(answer)
}

func (f *Feed) refuse(company, code string) {
	f.say("an audit batch was refused with %s; nothing of it was stored", code)
	if !ulid.MatchString(company) {
		if company = f.company(""); company == "" {
			return
		}
	}
	f.keep(&egret.AuditConfirmation{ContractVersion: egret.AuditBatchVersion, Company: company, Refused: code})
}

func (f *Feed) keep(answer *egret.AuditConfirmation) {
	f.answer = answer
	f.save()
}

func (f *Feed) save() {
	if f.o.Keeper != nil {
		if err := f.o.Keeper.Save(Kept{AuditConfirmation: f.answer, AsleepAt: f.asleepAt}); err != nil {
			f.say("the audit answer was not kept on disk: %v", err)
		}
	}
}

// Confirmation is the answer the next report carries: a copy of the last one, nil before any.
func (f *Feed) Confirmation() *egret.AuditConfirmation {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.answer == nil {
		return nil
	}
	answer := *f.answer
	return &answer
}

// Sleeping records the sleep notice at this time, as an asleep answer does; the zero time clears it.
func (f *Feed) Sleeping(at time.Time) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asleepAt = 0
	if !at.IsZero() {
		f.asleepAt = at.Unix()
	}
	f.save()
}

// AsleepAt is the sleep notice in Unix seconds, 0 when none.
func (f *Feed) AsleepAt() int64 {
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asleepAt
}

// SettingsSchemaVersion is the highest egret_settings version applied, 0 when the settings database is not set.
func (f *Feed) SettingsSchemaVersion() int {
	if f == nil {
		return 0
	}
	return f.o.SchemaVersion
}

func (f *Feed) say(format string, args ...any) {
	if f.o.Logf != nil {
		f.o.Logf("%s", fmt.Sprintf(format, args...))
	}
}
