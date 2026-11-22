package hookscheck

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// entry is one memory or knowledge entry a check writes versions of and reads back.
type entry struct {
	family string
	ref    hooks.EntryRef
	write  func(t *testing.T, version int, text string)
	live   func(t *testing.T) (int, string)
}

// threeVersions are the bodies of an entry written three times.
func threeVersions() []string {
	return []string{"version one", "version two", "version three"}
}

func entries(t *testing.T, s Stores, layer *hooks.Hooked, name string) []entry {
	t.Helper()
	return []entry{memoryEntry(s, layer, name), knowledgeEntry(s, layer, name)}
}

func memoryEntry(s Stores, layer *hooks.Hooked, name string) entry {
	return entry{
		family: hooks.FamilyMemory, ref: hooks.MemoryRef(KeyOf(name)),
		write: func(t *testing.T, version int, text string) {
			t.Helper()
			put(t, layer, name, version-1, text, Learned(hooks.StateApproved))
		},
		live: func(t *testing.T) (int, string) {
			t.Helper()
			record, _, err := s.Memory.Get(context.Background(), KeyOf(name))
			must(t, err)
			text, _ := record.Body.Fields["lastTopic"].(string)
			want(t, blockOf(record.Body.Envelope).EntryVersion == record.Version,
				"the record at version %d carries the learning block %+v", record.Version, record.Body.Envelope.Learning)
			return record.Version, text
		},
	}
}

func knowledgeEntry(s Stores, layer *hooks.Hooked, name string) entry {
	return entry{
		family: hooks.FamilyKnowledge, ref: docRef(name),
		write: func(t *testing.T, version int, text string) {
			t.Helper()
			got := storeDoc(t, s, layer, name, text, Learned(hooks.StateApproved))
			want(t, got == version, "storing %s gave version %d, want %d", text, got, version)
		},
		live: func(t *testing.T) (int, string) {
			t.Helper()
			found, err := s.Knowledge.SearchWords(context.Background(), Words("version"))
			must(t, err)
			at := slices.IndexFunc(found, func(p kwire.Passage) bool { return p.Document == name })
			want(t, at >= 0, "the document %s is not in the store", name)
			passage := found[max(at, 0)]
			return passage.Learning.EntryVersion, passage.Text
		},
	}
}

// Undoes writes an approved learned entry three times and undoes it: version 4 holds the body of version 2, the
// entry version and the store's version are both 4, and every earlier version is still kept.
func Undoes(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Fresh(t)
	layer := Layer(s)
	for _, e := range entries(t, s, layer, "undone") {
		for version, text := range threeVersions() {
			e.write(t, version+1, text)
		}
		undone, err := layer.Undo(ctx, e.ref, Approver)
		must(t, err)
		live, text := e.live(t)
		want(t, undone.Version == 4 && undone.UndoOf == 2 && live == 4 && text == "version two",
			"the %s undo gave version %d of %d, the store at %d holding %q", e.family, undone.Version, undone.UndoOf,
			live, text)
		kept, err := s.Versions.List(ctx, e.ref, 0)
		must(t, err)
		want(t, len(kept) == 4 && kept[0].Version == 4 && kept[len(kept)-1].Version == 1,
			"the %s undo left %d versions, want versions 4 down to 1", e.family, len(kept))
	}
}

// Boundaries refuses the undo of a first version with ErrFirstVersion, and holds a second undo to the version before
// the first undo instead of walking back two steps.
func Boundaries(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Fresh(t)
	layer := Layer(s)
	for _, e := range entries(t, s, layer, "first") {
		e.write(t, 1, "version one")
		_, err := layer.Undo(ctx, e.ref, Approver)
		want(t, errors.Is(err, hooks.ErrFirstVersion), "the %s undo of a first version gave %v", e.family, err)
	}
	for _, e := range entries(t, s, layer, "twice") {
		for version, text := range threeVersions() {
			e.write(t, version+1, text)
		}
		_, err := layer.Undo(ctx, e.ref, Approver)
		must(t, err)
		again, err := layer.Undo(ctx, e.ref, Approver)
		must(t, err)
		live, text := e.live(t)
		want(t, again.Version == 5 && again.UndoOf == 3 && live == 5 && text == "version three",
			"the %s second undo gave version %d of %d holding %q, want version 5 holding version three",
			e.family, again.Version, again.UndoOf, text)
	}
}

// Approves writes a waiting learned entry, finds it hidden, approves it, and finds a new approved version readable.
func Approves(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Fresh(t)
	layer := Layer(s)
	put(t, layer, "c-9", 0, "approved later", Learned(hooks.StateWaiting))
	storeDoc(t, s, layer, "later", "a version approved later", Learned(hooks.StateWaiting))
	hidden, err := layer.SearchWords(ctx, Words("version approved"))
	must(t, err)
	want(t, len(hidden) == 0, "the waiting passage was read before approval: %+v", hidden)
	for _, ref := range []hooks.EntryRef{hooks.MemoryRef(KeyOf("c-9")), docRef("later")} {
		approved, err := layer.Approve(ctx, ref, Approver)
		must(t, err)
		want(t, approved.Version == 2 && approved.Provenance.State == hooks.StateApproved &&
			approved.Provenance.ApprovedBy == Approver, "approving %s gave %+v", ref.Family, approved)
		_, err = layer.Approve(ctx, ref, Approver)
		want(t, errors.Is(err, hooks.ErrConflict), "approving an approved %s entry gave %v", ref.Family, err)
	}
	record, found, err := layer.Get(ctx, KeyOf("c-9"))
	must(t, err)
	want(t, found && record.Body.Fields["lastTopic"] == "approved later", "the approved record is still hidden: %+v",
		record)
	asked := knowledge.Query{Set: Set, Question: "version approved"}
	passages, err := knowledge.Search(ctx, layer.KnowledgeDriver(), asked)
	must(t, err)
	want(t, Holds(t, passages, "a version approved later"), "the approved passage is still hidden: %+v", passages)
}

// racing is a memory driver another writer beats to every put, or that fails every put.
type racing struct {
	memwire.Driver
	fails bool
}

var errPutFailed = errors.New("the put failed")

func (r racing) PutIfVersion(ctx context.Context, p memwire.Put) (memwire.PutResult, error) {
	if r.fails {
		return memwire.PutResult{}, errPutFailed
	}
	rival := p
	rival.Body = Body("the rival's body")
	_, rivalErr := r.Driver.PutIfVersion(ctx, rival)
	result, err := r.Driver.PutIfVersion(ctx, p)
	return result, errors.Join(rivalErr, err)
}

// LostRace puts a learned entry that loses its compare-and-set race to another writer, and one whose put fails: the
// layer reports the conflict and the failure, and no kept version holds a body that was never live.
func LostRace(t *testing.T, h Harness) {
	t.Helper()
	ctx, s := context.Background(), h.Fresh(t)
	put(t, Layer(s), "c-7", 0, "the live body", Learned(hooks.StateApproved))
	for _, fails := range []bool{false, true} {
		layer := hooks.New(racing{Driver: s.Memory, fails: fails}, s.Knowledge, s.Versions, Now)
		live, _, err := s.Memory.Get(ctx, KeyOf("c-7"))
		must(t, err)
		result, err := layer.Put(ctx, memwire.Put{Key: KeyOf("c-7"), Expected: live.Version, Body: Body("never live")},
			Learned(hooks.StateApproved))
		want(t, fails == errors.Is(err, errPutFailed) && (fails || result.Outcome == memwire.OutcomeConflict),
			"the lost put gave %+v %v", result, err)
	}
	kept, err := s.Versions.List(ctx, hooks.MemoryRef(KeyOf("c-7")), 0)
	must(t, err)
	want(t, len(kept) > 0 && !Holds(t, kept, "never live"), "the kept versions point at a body never live: %+v", kept)
	_, err = Layer(s).Undo(ctx, hooks.MemoryRef(KeyOf("c-7")), Approver)
	must(t, err)
	record, _, err := s.Memory.Get(ctx, KeyOf("c-7"))
	must(t, err)
	want(t, Holds(t, record, "the live body"), "after the lost race the undo restored %+v", record)
}
