package knowledge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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

// Planned is a sync worked out and not yet applied: its report, the documents to store, and those to remove.
type Planned struct {
	Report  Report
	store   []wire.Document
	embed   map[string]bool
	gone    []wire.DocumentRef
	markers []*MarkerToKeep
}

// Pricing is the embedding model a set is pinned to and the cost of a number of input tokens at its rate; nil when
// the set searches by words only.
type Pricing struct {
	Model      string
	Dimensions int
	Cost       func(tokensIn int) *events.Cost
}

// Plan reads every source of a set and compares it with the store: new, changed and deleted documents, documents with
// no structure, possible personal data in a set not marked personal, and the passages to embed with their cost. A
// source that fails is named and the others are still read. Nothing is written.
func Plan(
	ctx context.Context, driver wire.Driver, set *plan.Step, sources []Reader, pricing *Pricing,
) (Planned, error) {
	planned := Planned{Report: Report{Set: set.Set}, embed: map[string]bool{}}
	embeds := pricing != nil && driver.Declare().Abilities.Meaning && !personal(set)
	if embeds {
		planned.Report.Embedding = pricing.Model
		planned.Report.PersonalOverride = isPersonal(set)
	}
	for _, source := range sources {
		listing, err := source.Read(ctx, set)
		if err != nil {
			planned.Report.Failed = append(planned.Report.Failed, Skip{Name: source.Name(), Reason: err.Error()})
			continue
		}
		if err := planned.compare(ctx, driver, set, source.Name(), listing, embeds); err != nil {
			return planned, err
		}
	}
	if embeds && planned.Report.ToEmbed > 0 {
		planned.Report.Cost = pricing.Cost(planned.tokens())
	}
	return planned, nil
}

func isPersonal(set *plan.Step) bool {
	return set.DataClass == "personal" || set.DataClass == "secret"
}

func personal(set *plan.Step) bool {
	return isPersonal(set) && !set.PersonalEmbedding
}

func (p *Planned) compare(
	ctx context.Context, driver wire.Driver, set *plan.Step, source string, listing Listing, embeds bool,
) error {
	held, err := driver.ListDocuments(ctx, wire.Scope{Tenant: Tenant, Set: set.Set, Source: source})
	if err != nil {
		return fmt.Errorf("the knowledge store could not list %s: %w", source, err)
	}
	versions := map[string]string{}
	for _, ref := range held {
		versions[ref.Document] = ref.Version
	}
	if listing.Marker != nil {
		p.markers = append(p.markers, listing.Marker)
	}
	p.Report.NotRead = append(p.Report.NotRead, listing.NotRead...)
	p.Report.Refused = append(p.Report.Refused, listing.Refused...)
	for _, doc := range listing.Docs {
		p.flag(set, doc)
		was, kept := versions[doc.Document]
		if !p.sort(doc, was, kept, embeds) {
			continue
		}
		p.store = append(p.store, doc)
		if embeds {
			p.embed[doc.Document] = true
			p.Report.ToEmbed += len(doc.Passages)
		}
	}
	for _, ref := range held {
		if gone(listing, ref.Document) {
			p.gone = append(p.gone, ref)
			p.Report.Deleted = append(p.Report.Deleted, ref.Document)
		}
	}
	return nil
}

// gone says whether a kept document is deleted at its source: listed as deleted, or, in a whole listing, not listed.
func gone(listing Listing, document string) bool {
	if slices.Contains(listing.Deleted, document) {
		return true
	}
	return !listing.Incremental &&
		!slices.ContainsFunc(listing.Docs, func(doc wire.Document) bool { return doc.Document == document }) &&
		!slices.ContainsFunc(listing.Refused, func(skip Skip) bool { return skip.Name == document })
}

// sort puts a listed document in the report as new, changed, waiting or unchanged, and says whether it is stored.
func (p *Planned) sort(doc wire.Document, was string, kept, embeds bool) bool {
	switch {
	case !kept:
		p.Report.New = append(p.Report.New, doc.Document)
	case strings.TrimSuffix(was, wordsOnly) != doc.Version:
		p.Report.Changed = append(p.Report.Changed, doc.Document)
	case !embeds || was != doc.Version+wordsOnly:
		p.Report.Unchanged++
		return false
	default:
		p.Report.Waiting = append(p.Report.Waiting, doc.Document)
	}
	return true
}

func (p *Planned) flag(set *plan.Step, doc wire.Document) {
	text := strings.Builder{}
	for _, passage := range doc.Passages {
		text.WriteString(passage.Text + "\n")
	}
	if Unheaded(doc) {
		p.Report.Unstructured = append(p.Report.Unstructured, doc.Document)
	}
	if isPersonal(set) && set.PersonalEmbedding {
		p.Report.Personal = append(p.Report.Personal, Flag{Document: doc.Document, Kinds: []string{"a personal set"}})
		return
	}
	if kinds := personalIn(text.String()); len(kinds) > 0 && !isPersonal(set) {
		p.Report.Personal = append(p.Report.Personal, Flag{Document: doc.Document, Kinds: kinds})
	}
}

func (p *Planned) tokens() int {
	total := 0
	for _, doc := range p.store {
		if p.embed[doc.Document] {
			total += WorstTokens(textsOf(doc))
		}
	}
	return total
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
// removed, and what the embeddings cost.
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

// Apply stores the new and changed documents, each in one transaction, then removes the deleted ones, so a sync
// stopped midway leaves the set searchable. With the go-ahead and an embedder each stored document is embedded first;
// without them it is stored for search by words and its passages wait. Nothing unchanged is written.
func (p Planned) Apply(ctx context.Context, driver wire.Driver, embed Embedder) (Applied, error) {
	applied := Applied{Outcome: OutcomeSynced}
	for _, doc := range p.store {
		if err := p.keep(ctx, driver, embed, doc, &applied); err != nil {
			return applied, err
		}
	}
	for _, ref := range p.gone {
		n, err := driver.DeleteDocument(ctx, wire.Scope{Tenant: Tenant, Set: ref.Set, Source: ref.Source}, ref.Document)
		if err != nil {
			return applied, fmt.Errorf("the knowledge store could not remove %s: %w", ref.Document, err)
		}
		applied.Removed += n
	}
	for _, marker := range p.markers {
		if err := marker.Keep(ctx); err != nil {
			return applied, err
		}
	}
	switch {
	case len(p.Report.Failed) > 0:
		applied.Outcome = OutcomePartial
	case applied.Waiting > 0:
		applied.Outcome = OutcomeDeclined
	}
	return applied, nil
}

func (p Planned) keep(
	ctx context.Context, driver wire.Driver, embed Embedder, doc wire.Document, applied *Applied,
) error {
	stored := doc
	if p.embed[doc.Document] {
		stored.Version += wordsOnly
		if embed != nil {
			vectors, cost, err := embed(ctx, textsOf(doc))
			applied.Cost = addCost(applied.Cost, cost)
			switch {
			case errors.Is(err, ErrOverBudget):
				applied.Waiting += len(doc.Passages)
				applied.OverBudget += len(doc.Passages)
				applied.Reason = ErrOverBudget.Error()
			case err != nil:
				return fmt.Errorf("embedding %s: %w", doc.Document, err)
			default:
				stored.Version, stored.Vectors, stored.Model = doc.Version, vectors, p.Report.Embedding
				applied.Embedded += len(doc.Passages)
			}
		} else {
			applied.Waiting += len(doc.Passages)
		}
	}
	if _, _, err := driver.StoreDocument(ctx, Tenant, stored); err != nil {
		return fmt.Errorf("the knowledge store could not keep %s: %w", doc.Document, err)
	}
	applied.Documents++
	applied.Passages += len(doc.Passages)
	return nil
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
