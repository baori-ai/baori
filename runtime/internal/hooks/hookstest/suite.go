package hookstest

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// VersionsHarness makes the Versions under test, empty.
type VersionsHarness struct {
	Fresh func(t *testing.T) hooks.Versions
}

// HomeHarness makes the Home under test, empty.
type HomeHarness struct {
	Fresh func(t *testing.T) hooks.Home
}

const setName = "policies"

func entry(tenant, name string) hooks.EntryRef {
	return hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyKnowledge, Set: setName, Entry: name}
}

func versionOf(ref hooks.EntryRef, n int) hooks.Version {
	return hooks.Version{
		Ref: ref, Version: n, Body: json.RawMessage(`{"n":` + strconv.Itoa(n) + `}`),
		Provenance:  hooks.Provenance{Origin: hooks.OriginLearned, State: hooks.StateApproved, Lesson: "L-1"},
		SubjectKind: "customer", SubjectDigest: "digest-" + ref.Tenant,
		At: time.Date(2026, 11, 22, 9, 0, n, 0, time.UTC),
	}
}

// RunVersions runs every check of Versions.
func RunVersions(t *testing.T, h VersionsHarness) {
	t.Helper()
	t.Helper()
	t.Run("a version is kept once and read back", func(t *testing.T) { keptOnce(t, h) })
	t.Run("the last ten versions stay, newest first", func(t *testing.T) { lastTen(t, h) })
	t.Run("erasing a subject forgets its versions in its tenant only", func(t *testing.T) { erased(t, h) })
}

func keptOnce(t *testing.T, h VersionsHarness) {
	t.Helper()
	ctx, v, ref := context.Background(), h.Fresh(t), entry("acme", "refunds")
	must(t, v.Record(ctx, versionOf(ref, 1)))
	err := v.Record(ctx, versionOf(ref, 1))
	want(t, errors.Is(err, hooks.ErrConflict), "a version kept twice gave %v, want ErrConflict", err)
	got, found, err := v.Get(ctx, ref, 1)
	must(t, err)
	want(t, found && got.Provenance.Lesson == "L-1" && string(got.Body) == `{"n":1}`, "reading back gave %+v", got)
	_, found, err = v.Get(ctx, ref, 2)
	must(t, err)
	want(t, !found, "a version never kept was found")
	_, found, err = v.Get(ctx, entry("other", "refunds"), 1)
	must(t, err)
	want(t, !found, "another tenant read the version")
}

func lastTen(t *testing.T, h VersionsHarness) {
	t.Helper()
	ctx, v, ref := context.Background(), h.Fresh(t), entry("acme", "refunds")
	for n := 1; n <= hooks.KeepVersions+2; n++ {
		must(t, v.Record(ctx, versionOf(ref, n)))
	}
	all, err := v.List(ctx, ref, 0)
	must(t, err)
	want(t, len(all) == hooks.KeepVersions && all[0].Version == hooks.KeepVersions+2 &&
		all[len(all)-1].Version == 3, "listing gave %d versions, want versions 12 down to 3", len(all))
	two, err := v.List(ctx, ref, 2)
	must(t, err)
	want(t, len(two) == 2 && two[1].Version == hooks.KeepVersions+1, "a limit of two gave %d", len(two))
	_, found, err := v.Get(ctx, ref, 1)
	must(t, err)
	want(t, !found, "the oldest version outlived the last ten")
}

func erased(t *testing.T, h VersionsHarness) {
	t.Helper()
	ctx, v := context.Background(), h.Fresh(t)
	mine, theirs := entry("acme", "a"), entry("other", "a")
	for _, version := range []hooks.Version{versionOf(mine, 1), versionOf(mine, 2), versionOf(theirs, 1)} {
		must(t, v.Record(ctx, version))
	}
	gone, err := v.EraseSubject(ctx, "acme", "customer", "digest-acme")
	must(t, err)
	want(t, gone == 2, "erasing gave %d, want 2", gone)
	left, err := v.List(ctx, mine, 0)
	must(t, err)
	want(t, len(left) == 0, "%d versions of the erased subject remain", len(left))
	left, err = v.List(ctx, theirs, 0)
	must(t, err)
	want(t, len(left) == 1, "erasing one tenant's subject touched another tenant")
}

// RunHome runs every check of a Home.
func RunHome(t *testing.T, h HomeHarness) {
	t.Helper()
	t.Helper()
	t.Run("a stored document is listed once across pages", func(t *testing.T) { listed(t, h) })
	t.Run("an update needs the ETag it read", func(t *testing.T) { updated(t, h) })
}

func listed(t *testing.T, h HomeHarness) {
	t.Helper()
	ctx, home := context.Background(), h.Fresh(t)
	for n := range 5 {
		doc := hooks.HomeDocument{Set: setName, Name: "lesson-" + strconv.Itoa(n), Body: "learned"}
		tag, err := home.Store(ctx, doc)
		must(t, err)
		want(t, tag != "", "storing gave no ETag")
	}
	_, err := home.Store(ctx, hooks.HomeDocument{Set: "other", Name: "elsewhere"})
	must(t, err)
	_, err = home.Store(ctx, hooks.HomeDocument{Set: setName, Name: "lesson-0"})
	want(t, errors.Is(err, hooks.ErrHomeConflict), "storing a name twice gave %v", err)
	seen := map[string]int{}
	for page, cursor := 0, "start"; cursor != "" && page < 10; page++ {
		docs, next, err := home.List(ctx, setName, strings.TrimPrefix(cursor, "start"))
		must(t, err)
		for _, d := range docs {
			seen[d.Set+"/"+d.Name]++
		}
		cursor = next
	}
	want(t, len(seen) == 5, "the pages gave %v, want the five documents of the set once each", seen)
	for name, times := range seen {
		want(t, times == 1 && strings.HasPrefix(name, "policies/"), "%s listed %d times", name, times)
	}
}

func updated(t *testing.T, h HomeHarness) {
	t.Helper()
	ctx, home := context.Background(), h.Fresh(t)
	doc := hooks.HomeDocument{Set: setName, Name: "lesson", Body: "one"}
	first, err := home.Store(ctx, doc)
	must(t, err)
	doc.Body = "two"
	second, err := home.Update(ctx, doc, first)
	must(t, err)
	want(t, second != first, "an update kept the ETag %q", second)
	_, err = home.Update(ctx, doc, first)
	want(t, errors.Is(err, hooks.ErrHomeConflict), "an update on a stale ETag gave %v, want ErrHomeConflict", err)
	_, err = home.Update(ctx, hooks.HomeDocument{Set: setName, Name: "missing"}, first)
	want(t, errors.Is(err, hooks.ErrNoEntry), "an update of a missing document gave %v, want ErrNoEntry", err)
}
