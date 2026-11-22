package home_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
	"github.com/baori-ai/baori/runtime/internal/knowledge/home"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

const folder = "knowledge/policies"

func s3Home(f *s3Fake) *home.Home {
	return home.New(home.Config{
		Connection: "s3", Shape: home.S3{}, Caller: f,
		Folders: map[string]string{setPolicies: folder, setOther: "knowledge/other"},
		Tools:   home.Tools{Store: toolPut, List: toolList, Update: toolPut, Read: toolGet},
	})
}

func driveHome(f *driveFake) *home.Home {
	return home.New(home.Config{
		Connection: "drive", Shape: home.Drive{}, Caller: f,
		Folders: map[string]string{setPolicies: "folder-1", setOther: "folder-2"},
		Tools:   home.Tools{Store: "create-file", List: "list-files", Update: "update-file", Read: "download-file"},
	})
}

func learned(name, body, state string) hooks.HomeDocument {
	return hooks.HomeDocument{
		Set: setPolicies, Name: name, Body: body,
		Provenance: hooks.Provenance{
			Origin: hooks.OriginLearned, State: state, Lesson: "L-1",
			Evidence: []string{"three refunds asked the same"}, ApprovedBy: "owner",
		},
	}
}

// @obligation AC-25
// TestAHomeWritesOneDocumentAndRefusesAStaleUpdate stores a learned entry on a fake S3 connection and updates it from
// two writers holding one ETag: one document in the named folder, the first update wins, the second conflicts once.
func TestAHomeWritesOneDocumentAndRefusesAStaleUpdate(t *testing.T) {
	ctx, fake := context.Background(), newS3()
	h := s3Home(fake)
	etag, err := h.Store(ctx, learned("returns", "Refunds within thirty days.", hooks.StateApproved))
	if err != nil || etag == "" {
		t.Fatalf("store gave %q %v", etag, err)
	}
	keys := fake.Keys()
	if len(keys) != 1 || keys[0] != folder+"/returns.json" {
		t.Fatalf("the objects are %v, want one under %s", keys, folder)
	}
	checkWritten(t, fake.objects[keys[0]])
	first, err := h.Update(ctx, learned("returns", "Refunds within forty days.", hooks.StateApproved), etag)
	if err != nil || first == etag {
		t.Fatalf("the first update gave %q %v", first, err)
	}
	checkStaleUpdateRefused(ctx, t, h, fake, etag, keys[0])
}

func checkWritten(t *testing.T, text string) {
	t.Helper()
	var written map[string]any
	if err := json.Unmarshal([]byte(text), &written); err != nil {
		t.Fatal(err)
	}
	if written["data"] != "Refunds within thirty days." || written["approvedBy"] != "owner" ||
		written["reason"] == nil || written["lesson"] != "L-1" {
		t.Fatalf("the document carries %v, want reason, data and approver", written)
	}
}

func checkStaleUpdateRefused(ctx context.Context, t *testing.T, h *home.Home, fake *s3Fake, etag, key string) {
	t.Helper()
	before := fake.puts()
	_, err := h.Update(ctx, learned("returns", "Refunds never.", hooks.StateApproved), etag)
	if !errors.Is(err, hooks.ErrHomeConflict) {
		t.Fatalf("the second update gave %v, want ErrHomeConflict", err)
	}
	if fake.puts() != before {
		t.Fatalf("the stale update wrote %d more times, want none and no retry", fake.puts()-before)
	}
	if !strings.Contains(fake.objects[key], "forty days") {
		t.Fatalf("the first writer's text did not win: %s", fake.objects[key])
	}
}

// @obligation AC-26
// TestAnUnreachableHomeFailsSearchWithANamedError holds a search of an unreachable home, or one that fails after its
// first page, to hooks.ErrHomeUnreachable and no passage at all.
func TestAnUnreachableHomeFailsSearchWithANamedError(t *testing.T) {
	ctx, fake := context.Background(), newS3()
	h := s3Home(fake)
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		if _, err := h.Store(ctx, learned(name, "refund policy "+name, hooks.StateApproved)); err != nil {
			t.Fatal(err)
		}
	}
	search := home.Searcher{Home: h, Connection: "s3"}
	fake.Down = true
	passages, err := search.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if !errors.Is(err, hooks.ErrHomeUnreachable) || passages != nil {
		t.Fatalf("an unreachable home gave %v %v, want ErrHomeUnreachable and no passage", passages, err)
	}
	fake.Down = false
	fake.FailAt = len(fake.Calls) + 6
	passages, err = search.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if !errors.Is(err, hooks.ErrHomeUnreachable) || passages != nil {
		t.Fatalf("a home that failed part way gave %v %v, want no partial answer", passages, err)
	}
	passages, err = search.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if err != nil || len(passages) != 5 {
		t.Fatalf("the home came back and gave %d passages, %v, want five", len(passages), err)
	}
}

// @obligation AC-27
// TestWaitingEntriesStayHiddenOnAConnectionHome keeps a waiting entry out of every answer, whether the search ran
// first, failed, or ran again, until the entry is approved.
func TestWaitingEntriesStayHiddenOnAConnectionHome(t *testing.T) {
	ctx, fake := context.Background(), newS3()
	h := s3Home(fake)
	search := home.Searcher{Home: h, Connection: "s3", Now: func() time.Time { return time.Unix(0, 0).UTC() }}
	if _, err := h.Store(ctx, learned("approved", "refund within thirty days", hooks.StateApproved)); err != nil {
		t.Fatal(err)
	}
	waiting, err := h.Store(ctx, learned("waiting", "refund within ten days", hooks.StateWaiting))
	if err != nil {
		t.Fatal(err)
	}
	seen := func(want int) {
		t.Helper()
		got, err := search.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
		if err != nil || len(got) != want {
			t.Fatalf("search gave %d passages, %v, want %d", len(got), err, want)
		}
		for _, p := range got {
			if p.Document == "waiting" && want == 1 {
				t.Fatalf("the waiting entry was in the answer")
			}
		}
	}
	seen(1)
	fake.Down = true
	_, err = search.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if !errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Fatalf("a failed search gave %v", err)
	}
	fake.Down = false
	seen(1)
	seen(1)
	if _, err := h.Update(ctx, learned("waiting", "refund within ten days", hooks.StateApproved), waiting); err != nil {
		t.Fatal(err)
	}
	seen(2)
}

// @obligation AC-25
// TestTheHomeFollowsTheHooksConformanceOnBothPackages runs the one Home suite on the S3 and the Drive shapes.
func TestTheHomeFollowsTheHooksConformanceOnBothPackages(t *testing.T) {
	hookstest.RunHome(t, hookstest.HomeHarness{Fresh: func(*testing.T) hooks.Home { return s3Home(newS3()) }})
	hookstest.RunHome(t, hookstest.HomeHarness{Fresh: func(*testing.T) hooks.Home { return driveHome(newDrive()) }})
}
