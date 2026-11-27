package road

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Progress keeps one stage per environment, the latest, in environment order; a nil one records nothing.
func TestProgressKeepsTheLatestStagePerEnvironment(t *testing.T) {
	var none *Progress
	none.Set(staging, release(1), seams.StageLive)
	if none.Blocks() != nil {
		t.Fatal("a nil progress recorded")
	}
	p := &Progress{}
	for _, environment := range []string{"qa", staging, "dev", "qa"} {
		p.Set(environment, release(2), seams.StageReceived)
	}
	p.Set("qa", release(3), seams.StageLive)
	blocks := p.Blocks()
	if len(blocks) != 3 || blocks[0].Environment != "dev" || blocks[1].Environment != "qa" ||
		blocks[1].Stage != live || blocks[2].Environment != staging {
		t.Fatalf("got %+v, want dev, qa live, staging", blocks)
	}
}

// Sequences survive a restart through their file and refuse an older or equal sequence; a file that does not read is
// an error, never an empty history.
func TestSequencesSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	first := &Sequences{Dir: dir}
	if ok, err := first.Take(streamDesired, staging, 4); !ok || err != nil {
		t.Fatalf("got %v %v, want the first sequence taken", ok, err)
	}
	again := &Sequences{Dir: dir}
	if ok, _ := again.Take(streamDesired, staging, 4); ok {
		t.Fatal("an equal sequence was taken after a restart")
	}
	if ok, _ := again.Take(streamRollback, staging, 4); !ok {
		t.Fatal("another stream shared the sequence")
	}
	info, err := os.Stat(filepath.Join(dir, sequencesFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("got %v %v, want a 0600 file", info, err)
	}
	_ = os.WriteFile(filepath.Join(dir, sequencesFile), []byte("x"), 0o600)
	if _, err := (&Sequences{Dir: dir}).Take(streamDesired, staging, 9); err == nil {
		t.Fatal("a broken sequences file read as empty")
	}
	unreadable := filepath.Join(t.TempDir(), sequencesFile)
	_ = os.Mkdir(unreadable, 0o700)
	if _, err := (&Sequences{Dir: filepath.Dir(unreadable)}).Take(streamDesired, staging, 9); err == nil {
		t.Fatal("an unreadable sequences file read as empty")
	}
	if err := writeAtomic(filepath.Join(t.TempDir(), "none", "x"), nil); err == nil {
		t.Fatal("a write into a missing folder succeeded")
	}
}

// Two writers of the same people document both succeed; another bundle under the digest is refused.
func TestPeopleFilesRaceToTheSameDocument(t *testing.T) {
	dir := t.TempDir()
	store := PeopleFiles{Dir: dir}
	doc := seams.PeopleDocument{Digest: release(1), Environment: staging, Payload: []byte("p"), Bundle: []byte("b")}
	if err := os.MkdirAll(filepath.Join(dir, peopleFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	path, _ := store.path(doc.Digest)
	if err := linkOnce(path, []byte(`{"payload":"cA==","bundle":"Yg=="}`)); err != nil {
		t.Fatal(err)
	}
	if err := linkOnce(path, []byte("{}")); !errors.Is(err, seams.ErrExists) {
		t.Fatalf("got %v, want ErrExists for a second link", err)
	}
	if err := store.Put(context.Background(), doc); err != nil {
		t.Fatalf("got %v, want the same document accepted", err)
	}
	if err := linkOnce(filepath.Join(dir, "missing", "x.json"), nil); err == nil {
		t.Fatal("a link into a missing folder succeeded")
	}
	if err := (PeopleFiles{Dir: dir}).Put(context.Background(), seams.PeopleDocument{Digest: "x"}); err == nil {
		t.Fatal("a malformed digest was stored")
	}
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("cut") }

// The shared parts: a body cut off is bad-bundle, a header that does not parse is no media type, a plain error is
// state-not-writable, the clock never sleeps, and a handler with no limiter or sequences gets the defaults.
func TestTheSharedRoadParts(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/", brokenBody{})
	if _, code := readBody(r); code != chain.CodeBadBundle {
		t.Fatalf("got %q, want bad-bundle", code)
	}
	if mediaIs("not a media type;;", desiredType) {
		t.Fatal("a broken header matched")
	}
	w := httptest.NewRecorder()
	base{}.refuseErr(w, chain.DesiredRoute(), errors.New("disk"))
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), chain.CodeStateNotWritable) {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	base{}.refuseErr(w, chain.DesiredRoute(), chain.Refuse(chain.CodeDesiredOldSequence))
	if w.Code != http.StatusConflict {
		t.Fatalf("got %d, want 409", w.Code)
	}
	if (clock{now: clockNow}).Sleep(context.Background(), time.Hour) != nil || shaped("no-such", "", []byte("{}")) {
		t.Fatal("the clock slept or an unknown contract checked")
	}
	desired := NewDesiredHandler(DesiredOptions{Now: clockNow})
	rollback := NewRollbackHandler(RollbackOptions{Now: clockNow})
	if desired == nil || rollback == nil {
		t.Fatal("no handler with the defaults")
	}
}
