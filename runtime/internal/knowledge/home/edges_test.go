package home_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/home"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

type scripted struct {
	answers map[string]any
	err     map[string]error
}

func (s scripted) Call(_ context.Context, grant string, _ map[string]any) (any, error) {
	return s.answers[grant], s.err[grant]
}

func scriptedHome(s scripted) *home.Home {
	return home.New(home.Config{
		Connection: "s3", Shape: home.S3{}, Caller: s, Folders: map[string]string{setPolicies: folder},
		Tools: home.Tools{Store: toolPut, List: toolList, Update: toolPut, Read: toolGet},
	})
}

func listed(xml string) map[string]any { return map[string]any{fieldContent: xml} }

// @obligation AC-25
// TestShapeForNamesTheTwoPackagesAndNoOther checks that s3 and google-drive have a home shape and http has none.
func TestShapeForNamesTheTwoPackagesAndNoOther(t *testing.T) {
	for _, driver := range []string{"s3", "google-drive"} {
		if shape, ok := home.ShapeFor(driver); !ok || shape == nil {
			t.Errorf("%s has no shape", driver)
		}
	}
	if _, ok := home.ShapeFor("http"); ok {
		t.Error("http has a shape, but declares no documentHome")
	}
}

// @obligation AC-25
// TestAHomeRefusesWhatItCannotPlaceOrRead checks that a home refuses a document it cannot place or read back.
func TestAHomeRefusesWhatItCannotPlaceOrRead(t *testing.T) {
	ctx := context.Background()
	h := scriptedHome(scripted{answers: map[string]any{grantS3List: listed("<ListBucketResult></ListBucketResult>")}})
	doc := learned("n", "x", hooks.StateApproved)
	doc.Set = "elsewhere"
	if _, err := h.Store(ctx, doc); err == nil {
		t.Error("a set with no folder was stored")
	}
	if _, err := h.Update(ctx, doc, "e"); err == nil {
		t.Error("a set with no folder was updated")
	}
	if _, _, err := h.List(ctx, "elsewhere", ""); err == nil {
		t.Error("a set with no folder was listed")
	}
	if _, err := h.Update(ctx, learned("missing", "x", ""), "e"); !errors.Is(err, hooks.ErrNoEntry) {
		t.Errorf("a missing document gave %v, want ErrNoEntry", err)
	}
}

// @obligation AC-26
// TestEveryFailureOfTheConnectionIsAnUnreachableHome checks that every failed call reads as an unreachable home.
func TestEveryFailureOfTheConnectionIsAnUnreachableHome(t *testing.T) {
	ctx := context.Background()
	oneObject := listed("<ListBucketResult><Contents><Key>knowledge/policies/n.json</Key><ETag>e</ETag></Contents>" +
		"</ListBucketResult>")
	cases := map[string]scripted{
		"list fails":  {err: map[string]error{grantS3List: errDown}},
		"bad listing": {answers: map[string]any{grantS3List: listed("not xml")}},
		"read fails":  {answers: map[string]any{grantS3List: oneObject}, err: map[string]error{grantS3Get: errDown}},
	}
	for name, s := range cases {
		h := scriptedHome(s)
		if _, _, err := h.List(ctx, setPolicies, ""); !errors.Is(err, hooks.ErrHomeUnreachable) {
			t.Errorf("%s: list gave %v, want ErrHomeUnreachable", name, err)
		}
		readOnly := name == "read fails"
		if _, err := h.Store(ctx, learned("x", "x", "")); !errors.Is(err, hooks.ErrHomeUnreachable) && !readOnly {
			t.Errorf("%s: store gave %v, want ErrHomeUnreachable", name, err)
		}
	}
	writes := scripted{
		answers: map[string]any{grantS3List: oneObject},
		err:     map[string]error{grantS3Put: errDown},
	}
	h := scriptedHome(writes)
	if _, err := h.Store(ctx, learned("new", "x", "")); !errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Errorf("a failed put gave %v", err)
	}
	if _, err := h.Update(ctx, learned("n", "x", ""), "e"); !errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Errorf("a failed update gave %v", err)
	}
	if _, err := h.Update(ctx, learned("n", "x", ""), "e"); errors.Is(err, hooks.ErrHomeConflict) {
		t.Errorf("a matching ETag conflicted: %v", err)
	}
	broken := scriptedHome(scripted{err: map[string]error{grantS3List: errDown}})
	if _, err := broken.Update(ctx, learned("n", "x", ""), "e"); !errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Errorf("an update that could not list gave %v", err)
	}
}

// @obligation AC-26
// TestAHomeThatNeverEndsItsListingIsUnreachable checks that a listing that never ends makes the home unreachable.
func TestAHomeThatNeverEndsItsListingIsUnreachable(t *testing.T) {
	endless := listed("<ListBucketResult><IsTruncated>true</IsTruncated>" +
		"<NextContinuationToken>more</NextContinuationToken></ListBucketResult>")
	h := scriptedHome(scripted{answers: map[string]any{grantS3List: endless}})
	search := home.Searcher{Home: h, Connection: "s3"}
	got, err := search.Search(context.Background(), wire.Search{Set: setPolicies})
	if !errors.Is(err, hooks.ErrHomeUnreachable) || got != nil {
		t.Errorf("an endless listing gave %v %v", got, err)
	}
	if _, err := h.Store(context.Background(), learned("x", "x", "")); err != nil &&
		!errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Errorf("store over an endless listing gave %v", err)
	}
}

// @obligation AC-27
// TestSearchMatchesWordsLimitsAndReadsAnEmptyStateAsApproved checks word search, its limit and an empty state.
func TestSearchMatchesWordsLimitsAndReadsAnEmptyStateAsApproved(t *testing.T) {
	ctx, fake := context.Background(), newS3()
	h := s3Home(fake)
	plain := learned("plain", "Refund policy", "")
	plain.Provenance = hooks.Provenance{}
	docs := []hooks.HomeDocument{
		plain, learned("two", "refund window", hooks.StateApproved), learned("three", "shipping", hooks.StateApproved),
	}
	for _, d := range docs {
		if _, err := h.Store(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	search := home.Searcher{Home: h, Connection: "s3"}
	got, err := search.Search(ctx, wire.Search{Set: setPolicies, Words: "REFUND"})
	if err != nil || len(got) != 2 {
		t.Fatalf("two documents hold the word, got %d, %v", len(got), err)
	}
	if got[0].Learning.State != hooks.StateApproved {
		t.Errorf("an entry with no state read as %q", got[0].Learning.State)
	}
	if limited, _ := search.Search(ctx, wire.Search{Set: setPolicies, Limit: 1}); len(limited) != 1 {
		t.Errorf("the limit gave %d passages", len(limited))
	}
	if none, _ := search.Search(ctx, wire.Search{Set: setPolicies, Words: "refund warranty"}); len(none) != 0 {
		t.Errorf("a word the documents lack matched %d", len(none))
	}
}

// @obligation AC-25
// TestTheDriveShapeRefusesAnAnswerThatIsNotAListing checks that Drive refuses an answer that is not a listing.
func TestTheDriveShapeRefusesAnAnswerThatIsNotAListing(t *testing.T) {
	if _, _, err := (home.Drive{}).Entries(map[string]any{"files": "oops"}, ""); err == nil {
		t.Error("a files field that is not a list was read")
	}
	entries, next, err := (home.Drive{}).Entries(map[string]any{}, "")
	if err != nil || len(entries) != 0 || next != "" {
		t.Errorf("an empty answer gave %v %q %v", entries, next, err)
	}
}
