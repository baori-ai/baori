package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/memoryerase"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/subjects"
	"github.com/baori-ai/baori/runtime/internal/testenv"
)

const (
	erasedKind = "customer"
	erasedID   = "ana@example.com"
	keptID     = "bo@example.com"
)

// rotated is a live guard after a memory key rotation: records and held messages under key a, now the previous key,
// and under key b, the key the guard reads at start, plus records under an older key nothing names any more.
type rotated struct {
	service *subjects.Service
	driver  memorywire.Driver
	older   []byte
	keys    [][]byte
	held    []*testenv.Store
}

func rootOf(fill byte) []byte { return bytes.Repeat([]byte{fill}, 32) }

func rotatedGuard(t *testing.T, salt string) rotated {
	t.Helper()
	a, b := rootOf(0xa), rootOf(0xb)
	settings := map[string]string{
		memoryrules.KeyEnv: hex.EncodeToString(b), memoryrules.PreviousKeyEnv: hex.EncodeToString(a),
		memoryerase.SaltEnv: salt, "BAORI_HELD_DIR": t.TempDir(),
	}
	env := func(name string) string { return settings[name] }
	t.Cleanup(func() {
		subjects.Unregister(memoryerase.PreviousKeyPart)
		subjects.Unregister(phasehwire.HeldMessagesPart)
	})
	phasehwire.RegisterServerStores(env)
	s := serving{options: serveOptions{mode: engine.ModeLive}, env: env}
	memory, err := rotatingUnder(s, &memorystep.Store{Driver: fake.New(), Name: fake.Name, Durable: true}, b)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runs.Close() })
	g := rotated{
		service: subjectsOf(s, runs, engineParts{memory: memory}, runfolder.Indexer{}, nil),
		driver:  memory.Driver, older: rootOf(0x0), keys: [][]byte{a, b},
	}
	g.seed(t, settings["BAORI_HELD_DIR"])
	return g
}

func (g *rotated) seed(t *testing.T, dir string) {
	t.Helper()
	for _, root := range append([][]byte{g.older}, g.keys...) {
		g.remember(t, root, erasedID)
		g.remember(t, root, keptID)
	}
	for _, root := range g.keys {
		store, err := testenv.NewStore(dir, root, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		for _, to := range []string{erasedID, keptID} {
			held := testenv.Held{Connection: "mail", Recipients: []string{to}, Message: []byte(`{"to":["` + to + `"]}`)}
			if _, err := store.Put(held); err != nil {
				t.Fatal(err)
			}
		}
		g.held = append(g.held, store)
	}
}

func subjectUnder(t *testing.T, root []byte, id string) memorywire.Subject {
	t.Helper()
	digest := memorytest.Digest(t, memorytest.Derive(t, root).Digest, erasedKind, id)
	return memorywire.Subject{Tenant: memoryrules.DefaultTenant, SubjectKind: erasedKind, SubjectDigest: digest}
}

func (g *rotated) remember(t *testing.T, root []byte, id string) {
	t.Helper()
	subject := subjectUnder(t, root, id)
	key := memorywire.Key{
		Tenant: subject.Tenant, Memory: "notes", SubjectKind: subject.SubjectKind, SubjectDigest: subject.SubjectDigest,
	}
	body := memorywire.Body{Fields: map[string]any{"topic": "refund"}, Envelope: memorywire.Envelope{Written: time.Now()}}
	if _, err := g.driver.PutIfVersion(context.Background(), memorywire.Put{Key: key, Body: body}); err != nil {
		t.Fatal(err)
	}
}

func (g *rotated) records(t *testing.T, root []byte, id string) int {
	t.Helper()
	found, err := g.driver.ListSubject(context.Background(), subjectUnder(t, root, id))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, record := range found {
		if record.Key.Memory != memoryrules.MarkerMemory {
			count++
		}
	}
	return count
}

func (g *rotated) heldFor(id string) int {
	count := 0
	for _, store := range g.held {
		count += len(store.HeldFor(id))
	}
	return count
}

func erase(t *testing.T, g rotated) (subjects.Erased, error) {
	t.Helper()
	return g.service.Erase(context.Background(), subjects.Asked{Kind: erasedKind, ID: erasedID})
}

// TestAC26EraseMatchesCurrentAndPreviousKeyAndHeldMessages finds an erase after a rotation removing the subject's
// records under the key read at start and under BAORI_MEMORY_KEY_PREVIOUS, and the held messages sealed under either,
// while another person's records and held messages stay.
func TestAC26EraseMatchesCurrentAndPreviousKeyAndHeldMessages(t *testing.T) {
	g := rotatedGuard(t, "a salt of our own")
	shown, err := g.service.Show(context.Background(), subjects.Asked{Kind: erasedKind, ID: erasedID})
	if err != nil || len(shown.Records) != 1 || len(shown.Parts[memoryerase.PreviousKeyPart]) != 1 ||
		len(shown.Parts[phasehwire.HeldMessagesPart]) != 2 {
		t.Fatalf("show gave %+v (%v)", shown, err)
	}
	erased, err := erase(t, g)
	if err != nil {
		t.Fatalf("erase: %v", err)
	}
	cases := []struct {
		name      string
		got, want int
	}{
		{"records under the start key", erased.Records, 1},
		{"records under the previous key", erased.Parts[memoryerase.PreviousKeyPart], 1},
		{"held messages", erased.Parts[phasehwire.HeldMessagesPart], 2},
		{"left under the previous key", g.records(t, g.keys[0], erasedID), 0},
		{"left under the start key", g.records(t, g.keys[1], erasedID), 0},
		{"held left", g.heldFor(erasedID), 0},
		{"another person under the previous key", g.records(t, g.keys[0], keptID), 1},
		{"another person's held messages", g.heldFor(keptID), 2},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, c.got, c.want)
		}
	}
}

// TestAC27EraseRefusesWithoutSalt finds an erase with BAORI_ERASE_SALT unset refused with a sentence that names the
// setting, before any record or held message is removed, while show still answers.
func TestAC27EraseRefusesWithoutSalt(t *testing.T) {
	g := rotatedGuard(t, "")
	_, err := erase(t, g)
	if !errors.Is(err, subjects.ErrNoSalt) || !strings.Contains(err.Error(), "BAORI_ERASE_SALT is not set") ||
		!strings.Contains(err.Error(), "nothing was erased") {
		t.Fatalf("got %v, want a refusal naming BAORI_ERASE_SALT", err)
	}
	for at, root := range g.keys {
		if got := g.records(t, root, erasedID); got != 1 {
			t.Errorf("key %d: got %d records, want 1", at, got)
		}
	}
	if got := g.heldFor(erasedID); got != 2 {
		t.Errorf("got %d held messages, want 2", got)
	}
	if _, err := g.service.Show(context.Background(), subjects.Asked{Kind: erasedKind, ID: erasedID}); err != nil {
		t.Errorf("show with no salt: %v", err)
	}
}

// TestAC28EraseNamesOlderKeysItCouldNotMatch finds records under a key older than the previous one left by the erase,
// and the part that reached the previous key telling the person so in a sentence with the next step.
func TestAC28EraseNamesOlderKeysItCouldNotMatch(t *testing.T) {
	g := rotatedGuard(t, "a salt of our own")
	if _, err := erase(t, g); err != nil {
		t.Fatalf("erase: %v", err)
	}
	if got := g.records(t, g.older, erasedID); got != 1 {
		t.Fatalf("got %d records under the older key, want the 1 the erase cannot match", got)
	}
	var note string
	for _, part := range subjects.Registered() {
		if noted, ok := part.(interface{ Note() string }); ok && part.Name() == memoryerase.PreviousKeyPart {
			note = noted.Note()
		}
	}
	for _, want := range []string{"older than BAORI_MEMORY_KEY_PREVIOUS", "may remain", "erase the subject again"} {
		if !strings.Contains(note, want) {
			t.Errorf("the note %q does not say %q", note, want)
		}
	}
}

// TestThePreviousKeyPartIsOnlyOnALiveKeyedGuard takes the part out on a fakes guard, which has no previous key.
func TestThePreviousKeyPartIsOnlyOnALiveKeyedGuard(t *testing.T) {
	rotatedGuard(t, "a salt of our own")
	subjectsOf(serving{options: serveOptions{mode: engine.ModeFakes}, env: envWith("")}, nil, engineParts{},
		runfolder.Indexer{}, nil)
	for _, part := range subjects.Registered() {
		if part.Name() == memoryerase.PreviousKeyPart {
			t.Fatal("a fakes guard kept the previous key part")
		}
	}
}

// TestThePreviousKeyPartFindsNothingWithNoIDAsked keeps a show and an erase with no asked id empty.
func TestThePreviousKeyPartFindsNothingWithNoIDAsked(t *testing.T) {
	part := memoryerase.PreviousKeyRecords{Driver: fake.New()}
	shown, showErr := part.Show(context.Background(), memoryrules.DefaultTenant, erasedKind, "d")
	removed, err := part.Erase(context.Background(), memoryrules.DefaultTenant, erasedKind, "d")
	if len(shown) != 0 || showErr != nil || removed != 0 || err != nil {
		t.Fatalf("got %v (%v) and %d (%v), want nothing", shown, showErr, removed, err)
	}
}

// TestAFakesGuardErasesWithNoSalt keeps the salt gate to a live guard: a fakes guard, which holds no real person's
// data and writes no receipt, erases its memory records with BAORI_ERASE_SALT unset.
func TestAFakesGuardErasesWithNoSalt(t *testing.T) {
	memory := &memorystep.Store{Driver: fake.New(), Name: fake.Name, Key: rootOf(0xc)}
	s := serving{options: serveOptions{mode: engine.ModeFakes}, env: envWith("")}
	if got := saltGatedMemory(s, memory); got != memory {
		t.Fatalf("a fakes guard gated its memory store on the erase salt: %+v", got)
	}
	live := saltGatedMemory(serving{options: serveOptions{mode: engine.ModeLive}, env: envWith("")}, memory)
	if _, gated := live.Driver.(memoryerase.SaltGated); !gated {
		t.Fatalf("a live guard did not gate its memory store on the erase salt: %T", live.Driver)
	}
}
