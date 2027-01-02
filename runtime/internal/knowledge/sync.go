package knowledge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// wordsOnly marks the stored version of a document kept without vectors, so the next sync offers its embedding again
// without reading it as changed.
const wordsOnly = "+words"

// The ways a sync can end, as knowledge.synced says.
const (
	OutcomeSynced   = "synced"
	OutcomeDeclined = "declined"
	OutcomePartial  = "partial"
	OutcomeSkipped  = "skipped"
)

// ErrSyncing marks a sync of a set that another sync of it is running.
var ErrSyncing = errors.New("a sync of this set is already running")

// ErrNoSourceRead marks a sync in which every source failed before anything was read in: the run fails naming each
// source and why, rather than ending with a partial answer.
var ErrNoSourceRead = errors.New("no source of the set could be read")

// ErrOverBudget is what an embedder gives when the month budget left cannot hold a document's embeddings: the
// document is kept for search by words and its passages wait for a later sync.
var ErrOverBudget = errors.New("the month budget left cannot hold these embeddings")

// Embedder gives a vector for each text and what the call cost, within the budget the guard holds for it.
type Embedder func(ctx context.Context, texts []string) ([][]float64, *events.Cost, error)

// Report is what a sync will do or did, by document name and counts only: never a passage text or a personal value.
type Report struct {
	Set              string       `json:"set"`
	New              []string     `json:"new"`
	Changed          []string     `json:"changed"`
	Deleted          []string     `json:"deleted"`
	Waiting          []string     `json:"waiting"`
	Unchanged        int          `json:"unchanged"`
	Unstructured     []string     `json:"unstructured"`
	Personal         []Flag       `json:"personal"`
	NotRead          []Skip       `json:"notRead"`
	Refused          []Skip       `json:"refused"`
	Failed           []Skip       `json:"failed"`
	Embedding        string       `json:"embedding,omitempty"`
	ToEmbed          int          `json:"toEmbed"`
	Cost             *events.Cost `json:"cost,omitempty"`
	PersonalOverride bool         `json:"personalOverride,omitempty"`
}

// Planned is a sync worked out and not yet applied: its report and the pages of documents it read, to go through
// one item per document.
type Planned struct {
	Report Report
	docs   *Documents
}

// Pricing is the embedding model a set is pinned to and the cost of a number of input tokens at its rate; nil when
// the set searches by words only.
type Pricing struct {
	Model      string
	Dimensions int
	Cost       func(tokensIn int) *events.Cost
}

// Plan reads every source of a set page by page and compares it with the store: new, changed and deleted documents,
// documents with no structure, possible personal data in a set not marked personal, and the passages to embed with
// their cost. A source that fails is named and the others are still read. Nothing is written.
func Plan(
	ctx context.Context, driver wire.Driver, set *plan.Step, sources []Reader, pricing *Pricing,
) (Planned, error) {
	planned := Resumed(driver, set, sources, pricing)
	for bookmark := ""; ; {
		page, err := planned.docs.Next(ctx, bookmark)
		if err != nil {
			planned.Report = planned.docs.report
			return planned, err
		}
		if page.Done {
			break
		}
		bookmark = page.Bookmark
	}
	report := &planned.docs.report
	if planned.docs.embeds && report.ToEmbed > 0 {
		report.Cost = pricing.Cost(planned.docs.tokens)
	}
	planned.Report = *report
	return planned, nil
}

// Resumed is a sync to go on with from a checkpoint: nothing is read until the loop asks for the page after its
// bookmark, and its report holds only the set's name and embedding model.
func Resumed(driver wire.Driver, set *plan.Step, sources []Reader, pricing *Pricing) Planned {
	embeds := pricing != nil && driver.Declare().Abilities.Meaning && !personal(set)
	docs := newDocuments(driver, set, sources, embeds)
	if embeds {
		docs.report.Embedding = pricing.Model
		docs.report.PersonalOverride = isPersonal(set)
	}
	return Planned{Report: docs.report, docs: docs}
}

func isPersonal(set *plan.Step) bool {
	return set.DataClass == "personal" || set.DataClass == "secret"
}

func personal(set *plan.Step) bool {
	return isPersonal(set) && !set.PersonalEmbedding
}

// WorstTokens is the most input tokens a call embedding these texts can be charged: never fewer than their bytes.
func WorstTokens(texts []string) int {
	total := 0
	for _, text := range texts {
		total += len(text) + 7
	}
	return total
}

// Applied is what applying a sync did: documents and passages stored, passages embedded and still waiting, documents
// removed that the set held before the sync, each once, and what the embeddings cost.
type Applied struct {
	Documents int
	Passages  int
	Embedded  int
	Waiting   int
	Removed   int
	Cost      *events.Cost
	Outcome   string
	// OverBudget counts the waiting passages the month budget could not hold, and Reason says why they wait.
	OverBudget int
	Reason     string
}

// Progress is where an applied sync keeps its place: the checkpoint it goes on from, told after every page so a
// checkpoint can be written, and told where the loop got to. The zero Progress keeps none.
type Progress struct {
	Resume *loop.Resume
	Page   func(bookmark string, results []loop.Result, carried any) bool
	Ended  func(loop.Outcome)
}

// Apply stores the new and changed documents, each in one transaction, then removes the deleted ones, so a sync
// stopped midway leaves the set searchable. With the go-ahead and an embedder each stored document is embedded first;
// without them it is stored for search by words and its passages wait. Nothing unchanged is written.
func (p Planned) Apply(ctx context.Context, _ wire.Driver, embed Embedder) (Applied, error) {
	return p.ApplyFrom(ctx, embed, Progress{})
}

// ApplyFrom applies the sync as a for each loop through the loop driver, one item per document in one lane, from the
// checkpoint the progress gives. A document a checkpoint holds is not written again; one written after it is found
// unchanged when its page is read again, so no document is written twice.
func (p Planned) ApplyFrom(ctx context.Context, embed Embedder, progress Progress) (Applied, error) {
	var stopped error
	l := loop.Loop{
		Items: p.docs, Lanes: 1, Page: progress.Page,
		Body: func(ctx context.Context, item loop.Item, _ any) (any, bool) {
			done, err := p.docs.handle(ctx, embed, p.Report.Embedding, item.Value.(entry))
			if err != nil {
				stopped = err
				return nil, false
			}
			return done, true
		},
	}
	var before []loop.Result
	if progress.Resume != nil {
		l.Bookmark, before = progress.Resume.Bookmark, progress.Resume.Results
	}
	results := make([]Done, 0, len(before))
	for _, result := range before {
		results = append(results, DoneOf(result.Value))
	}
	p.docs.goOn(results)
	out := loop.Run(ctx, l)
	if progress.Ended != nil {
		progress.Ended(out)
	}
	for _, result := range out.Results {
		results = append(results, DoneOf(result.Value))
	}
	return p.close(ctx, out, stopped, results)
}

// close ends an applied sync from what its items did: the error that stopped it, the sentence naming each source when
// every source failed before anything was read in, or the removals and markers of a sync that went through.
func (p Planned) close(ctx context.Context, out loop.Outcome, stopped error, results []Done) (Applied, error) {
	applied := tally(results)
	switch {
	case out.Err != nil:
		return applied, out.Err
	case stopped != nil:
		return applied, stopped
	case !out.Finished:
		return applied, ctx.Err()
	}
	if err := p.noneRead(results, applied); err != nil {
		return applied, err
	}
	removed, err := p.docs.finish(ctx, results)
	applied.Removed += removed
	return applied, err
}

// noneRead is the error of a sync whose every source failed and that stored and removed nothing, naming each source
// with why it failed; nil when a source was read, something was read in, or the set has no source. A sync where only
// some sources failed stays partial.
func (p Planned) noneRead(results []Done, applied Applied) error {
	failed := map[int]string{}
	for _, done := range results {
		if done.Kind == ItemFailed {
			failed[done.At] = done.Source
		}
	}
	if len(failed) == 0 || len(failed) < len(p.docs.sources) || applied.Documents > 0 || applied.Removed > 0 {
		return nil
	}
	why := map[string]string{}
	for _, skip := range p.docs.report.Failed {
		why[skip.Name] = skip.Reason
	}
	named := make([]string, 0, len(failed))
	for at := range len(p.docs.sources) {
		name := failed[at]
		if reason := why[name]; reason != "" {
			name += " (" + reason + ")"
		}
		named = append(named, name)
	}
	return fmt.Errorf("%w: %s; give the connection its access back, then sync again", ErrNoSourceRead,
		strings.Join(named, "; "))
}

// tally adds up what the items of a sync did.
func tally(results []Done) Applied {
	applied := Applied{Outcome: OutcomeSynced}
	failed := false
	for _, done := range results {
		switch done.Kind {
		case ItemStored:
			applied.Documents++
			applied.Passages += done.Passages
			applied.Embedded += done.Embedded
			applied.Waiting += done.Waiting
			applied.OverBudget += done.OverBudget
			applied.Cost = addCost(applied.Cost, done.Cost)
		case ItemDeleted:
			applied.Removed += done.Removed
		case ItemFailed:
			failed = true
		}
	}
	if applied.OverBudget > 0 {
		applied.Reason = ErrOverBudget.Error()
	}
	switch {
	case failed:
		applied.Outcome = OutcomePartial
	case applied.Waiting > 0:
		applied.Outcome = OutcomeDeclined
	}
	return applied
}

func textsOf(doc wire.Document) []string {
	texts := make([]string, len(doc.Passages))
	for i, passage := range doc.Passages {
		texts[i] = passage.Address + "\n" + passage.Text
	}
	return texts
}

// Event is the knowledge.synced value of an applied sync: counts and the outcome only.
func (p Planned) Event(applied Applied) map[string]any {
	value := map[string]any{
		"set": p.Report.Set, "documents": applied.Documents, "passages": applied.Passages,
		"removed": applied.Removed, "unstructured": len(p.Report.Unstructured),
		"possiblyPersonal": len(p.Report.Personal), "notRead": len(p.Report.NotRead) + len(p.Report.Refused),
		"embedded": applied.Embedded, "waiting": applied.Waiting, "outcome": applied.Outcome,
	}
	if p.Report.PersonalOverride {
		value["personalOverride"] = true
	}
	if applied.OverBudget > 0 {
		value["overBudget"], value["reason"] = applied.OverBudget, applied.Reason
	}
	if applied.Cost != nil {
		value["cost"] = applied.Cost
	}
	return value
}

// addCost adds one embedding call's cost to a sync's, both at the one pinned rate.
func addCost(total, cost *events.Cost) *events.Cost {
	if cost == nil {
		return total
	}
	if total == nil {
		copied := *cost
		if cost.Money != nil {
			money := *cost.Money
			copied.Money = &money
		}
		return &copied
	}
	total.TokensIn += cost.TokensIn
	if cost.Money != nil && total.Money != nil {
		total.Money.Amount += cost.Money.Amount
	}
	return total
}
