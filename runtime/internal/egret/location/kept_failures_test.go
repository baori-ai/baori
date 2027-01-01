package location

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// blockFolder puts a file where the gate keeps a folder of records, so nothing in it reads or is written.
func (r *opsRig) blockFolder(t *testing.T, folder string) {
	t.Helper()
	path := filepath.Join(r.dir, folder)
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-110 AC-112
func TestAC110WhatTheGateCannotKeepOrReadIsNeverAnsweredAsDone(t *testing.T) {
	const notKept = chain.CodeStateNotWritable
	t.Run("the choice of a sleep", func(t *testing.T) {
		r, c := handRig(t)
		r.blockFolder(t, sleepFolder)
		r.send(t, person, r.ask(OpSleepSet, mode(drivers.SleepStayAwake))).is(t, http.StatusInternalServerError, notKept)
		if c.rests["baori-env-"+staging] != [2]float64{0, 300} {
			t.Errorf("AC-110 the database rests as %v, though nobody can hand it back", c.rests)
		}
		r.ends(t, person, endWish).is(t, http.StatusInternalServerError, notKept)
	})
	t.Run("the access record", func(t *testing.T) {
		r, _ := handRig(t)
		r.blockFolder(t, accessFolder)
		for _, operation := range []string{OpAccessRestore, OpAccessEnd} {
			r.send(t, person, r.ask(operation)).is(t, http.StatusInternalServerError, notKept)
		}
		r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusForbidden, chain.CodeGateEgretAccessEnded)
	})
	t.Run("the environments it holds", func(t *testing.T) {
		r, c := handRig(t)
		if err := os.Mkdir((&AttachedFiles{Dir: r.dir}).path(place, "spoilt"), 0o700); err != nil {
			t.Fatal(err)
		}
		r.ends(t, person, endWish).is(t, http.StatusInternalServerError, notKept)
		if made := c.made(); len(made) != 0 {
			t.Errorf("AC-110 the cloud was asked %v", made)
		}
	})
}

// AC-110: an end that finds its own notes unreadable starts over and still finishes.
func TestAC110AnEndWithNotesThatDoNotReadStartsOverAndFinishes(t *testing.T) {
	r, c := handRig(t)
	path := filepath.Join(r.dir, accessFolder, accessRecord)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.ends(t, person, endWish).good(t)
	if made := c.made(); len(made) != 2 {
		t.Errorf("AC-110 the cloud was asked %v, want a wake of each environment", made)
	}
}

// What a crash left half written is no attachment, and an attachment nobody can read is never passed over: it may be
// the one that shares an environment.
//
// @obligation AC-112
func TestAC112OnlyKeptRecordsCountAsAttachmentsAndABrokenOneIsAnError(t *testing.T) {
	files := &AttachedFiles{Dir: t.TempDir()}
	held := Attachment{Account: "123456789012", LocationID: "a", EnvironmentID: "b"}
	if err := files.Mark(place, staging, held); err != nil {
		t.Fatal(err)
	}
	half := os.CopyFS(filepath.Join(files.Dir, attachedFolder), fstest.MapFS{
		".kept-123": {Data: []byte(`{"location_id":"a","environment_id":"b"}`), Mode: 0o600},
	})
	if half != nil {
		t.Fatal(half)
	}
	if sharing, err := files.Sharing(held); err != nil || len(sharing) != 1 {
		t.Fatalf("a half written file counts: %d attachments, %v", len(sharing), err)
	}
	if err := os.WriteFile(files.path(place, qa), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if all, err := files.All(); err == nil {
		t.Fatalf("a record nobody can read was passed over: %v", all)
	}
}
