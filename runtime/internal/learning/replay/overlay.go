package replay

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	kfake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// knowledgeOverlay puts a trial's documents in front of the guard's knowledge: a search finds the trial's passages
// first and the guard's after them, leaving out a guard document the trial holds again, and every write stays in the
// trial, so the guard's documents are never changed by a replay.
type knowledgeOverlay struct {
	back  kwire.Driver
	front *kfake.Driver
}

var _ kwire.Driver = knowledgeOverlay{}

func (o knowledgeOverlay) Declare() kwire.Declaration { return o.back.Declare() }

func (o knowledgeOverlay) StoreDocument(ctx context.Context, tenant string, d kwire.Document) (int, int, error) {
	return o.front.StoreDocument(ctx, tenant, d)
}

func (o knowledgeOverlay) DeleteDocument(ctx context.Context, scope kwire.Scope, document string) (int, error) {
	return o.front.DeleteDocument(ctx, scope, document)
}

func (o knowledgeOverlay) DeleteSubject(ctx context.Context, tenant, kind, digest string) (int, error) {
	return o.front.DeleteSubject(ctx, tenant, kind, digest)
}

func (o knowledgeOverlay) SearchWords(ctx context.Context, search kwire.Search) ([]kwire.Passage, error) {
	front, _ := o.front.SearchWords(ctx, search)
	back, err := o.back.SearchWords(ctx, search)
	return o.merged(ctx, search, front, back), err
}

func (o knowledgeOverlay) SearchMeaning(ctx context.Context, search kwire.Search) ([]kwire.Passage, error) {
	back, err := o.back.SearchMeaning(ctx, search)
	return o.merged(ctx, search, nil, back), err
}

func (o knowledgeOverlay) merged(
	ctx context.Context, search kwire.Search, front, back []kwire.Passage,
) []kwire.Passage {
	held := o.held(ctx, kwire.Scope{Tenant: search.Tenant, Set: search.Set})
	found := slices.Concat(front, slices.DeleteFunc(back, func(p kwire.Passage) bool { return held[p.Document] }))
	if search.Limit > 0 && len(found) > search.Limit {
		found = found[:search.Limit]
	}
	return found
}

func (o knowledgeOverlay) held(ctx context.Context, scope kwire.Scope) map[string]bool {
	refs, _ := o.front.ListDocuments(ctx, scope)
	held := map[string]bool{}
	for _, ref := range refs {
		held[ref.Document] = true
	}
	return held
}

func (o knowledgeOverlay) ListDocuments(ctx context.Context, scope kwire.Scope) ([]kwire.DocumentRef, error) {
	front, _ := o.front.ListDocuments(ctx, scope)
	back, err := o.back.ListDocuments(ctx, scope)
	held := o.held(ctx, scope)
	return slices.Concat(front, slices.DeleteFunc(back, func(r kwire.DocumentRef) bool { return held[r.Document] })), err
}

func (o knowledgeOverlay) Count(ctx context.Context, scope kwire.Scope) (kwire.Counted, error) {
	refs, err := o.ListDocuments(ctx, scope)
	counted := kwire.Counted{Documents: len(refs)}
	for _, ref := range refs {
		counted.Passages += ref.Passages
	}
	return counted, err
}

// memoryOverlay puts a trial's records in front of the guard's memory: a read finds the trial's record first, a write
// or a delete stays in the trial, and the guard's records are never written by a replay.
type memoryOverlay struct {
	back  memwire.Driver
	mu    sync.Mutex
	front map[memwire.Key]memwire.Record
	gone  map[memwire.Key]bool
}

var _ memwire.Driver = (*memoryOverlay)(nil)

func newMemoryOverlay(back memwire.Driver) *memoryOverlay {
	return &memoryOverlay{back: back, front: map[memwire.Key]memwire.Record{}, gone: map[memwire.Key]bool{}}
}

func (o *memoryOverlay) Declare() memwire.Declaration { return o.back.Declare() }

func (o *memoryOverlay) Get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.get(ctx, key)
}

func (o *memoryOverlay) get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error) {
	if record, held := o.front[key]; held {
		return record, true, nil
	}
	if o.gone[key] {
		return memwire.Record{}, false, nil
	}
	return o.back.Get(ctx, key)
}

// PutIfVersion stores in the trial. A put that replaces another key drops that record from the trial too, whether it
// stored or the newer record won, as a store does in one transaction.
func (o *memoryOverlay) PutIfVersion(ctx context.Context, put memwire.Put) (memwire.PutResult, error) {
	replaces, err := put.CheckReplaces()
	if err != nil {
		return memwire.PutResult{}, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if replaces {
		defer o.drop(ctx, *put.Replaces)
	}
	current, _, err := o.get(ctx, put.Key)
	if err != nil {
		return memwire.PutResult{}, err
	}
	if current.Version != put.Expected {
		return memwire.PutResult{Outcome: memwire.OutcomeConflict, Version: current.Version}, nil
	}
	o.front[put.Key] = memwire.Record{Key: put.Key, Version: current.Version + 1, Expires: put.Expires, Body: put.Body}
	delete(o.gone, put.Key)
	return memwire.PutResult{Outcome: memwire.OutcomeStored, Version: current.Version + 1}, nil
}

// place puts a candidate's record in the trial over the guard's record of its key, its fields over the guard's.
func (o *memoryOverlay) place(ctx context.Context, put memwire.Put) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	current, _, err := o.get(ctx, put.Key)
	if err != nil {
		return err
	}
	fields := maps.Clone(current.Body.Fields)
	if fields == nil {
		fields = map[string]any{}
	}
	maps.Copy(fields, put.Body.Fields)
	body := memwire.Body{Fields: fields, Envelope: current.Body.Envelope}
	o.front[put.Key] = memwire.Record{Key: put.Key, Version: current.Version + 1, Expires: put.Expires, Body: body}
	delete(o.gone, put.Key)
	return nil
}

func (o *memoryOverlay) Delete(ctx context.Context, key memwire.Key) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, found, err := o.get(ctx, key)
	if err != nil || !found {
		return 0, err
	}
	o.drop(ctx, key)
	return 1, nil
}

// drop removes a key from the trial, and hides the guard's record of it when the guard holds one.
func (o *memoryOverlay) drop(ctx context.Context, key memwire.Key) {
	delete(o.front, key)
	if _, inBack, _ := o.back.Get(ctx, key); inBack {
		o.gone[key] = true
	}
}

func (o *memoryOverlay) DeleteSubject(ctx context.Context, subject memwire.Subject) (int, error) {
	records, err := o.ListSubject(ctx, subject)
	if err != nil {
		return 0, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, record := range records {
		o.drop(ctx, record.Key)
	}
	return len(records), nil
}

func (o *memoryOverlay) ListSubject(ctx context.Context, subject memwire.Subject) ([]memwire.Record, error) {
	back, err := o.back.ListSubject(ctx, subject)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	found := slices.DeleteFunc(back, func(r memwire.Record) bool { return o.shadowed(r.Key) })
	for key, record := range o.front {
		if key.Tenant == subject.Tenant && key.SubjectKind == subject.SubjectKind &&
			key.SubjectDigest == subject.SubjectDigest {
			found = append(found, record)
		}
	}
	return found, nil
}

func (o *memoryOverlay) shadowed(key memwire.Key) bool {
	_, held := o.front[key]
	return held || o.gone[key]
}

func (o *memoryOverlay) ScanExpired(ctx context.Context, scan memwire.Scan) ([]memwire.Key, error) {
	back, err := o.back.ScanExpired(ctx, scan)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	keys := slices.DeleteFunc(back, o.shadowed)
	for key, record := range o.front {
		if key.Tenant == scan.Tenant && record.Expires != nil && record.Expires.Before(scan.Now) {
			keys = append(keys, key)
		}
	}
	if scan.Limit > 0 && len(keys) > scan.Limit {
		keys = keys[:scan.Limit]
	}
	return keys, nil
}

func (o *memoryOverlay) Count(ctx context.Context, of memwire.CountOf) (int, error) {
	n, err := o.back.Count(ctx, of)
	if err != nil {
		return 0, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for key := range maps.Keys(o.front) {
		if _, inBack, _ := o.back.Get(ctx, key); counted(key, of) && !inBack {
			n++
		}
	}
	for key := range o.gone {
		if counted(key, of) {
			n--
		}
	}
	return n, nil
}

// ScanRelock gives the guard's page with the trial over it: a record the trial holds in place of the guard's, a record
// it deleted left out, and a record only the trial holds added where it sorts within the page.
func (o *memoryOverlay) ScanRelock(ctx context.Context, scan memwire.RelockScan) (memwire.RelockPage, error) {
	page, err := o.back.ScanRelock(ctx, scan)
	if err != nil {
		return memwire.RelockPage{}, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	found := slices.DeleteFunc(page.Records, func(r memwire.Record) bool { return o.shadowed(r.Key) })
	for key, record := range o.front {
		if key.Tenant == scan.Tenant && key.Memory == scan.Memory && key.SubjectKind == scan.Kind &&
			key.SubjectDigest > scan.After && (page.Done || key.SubjectDigest <= page.Next) {
			found = append(found, record)
		}
	}
	slices.SortFunc(found, func(a, b memwire.Record) int {
		return strings.Compare(a.Key.SubjectDigest, b.Key.SubjectDigest)
	})
	page.Records = found
	return page, nil
}

func counted(key memwire.Key, of memwire.CountOf) bool {
	return key.Tenant == of.Tenant && (of.Memory == "" || key.Memory == of.Memory)
}
