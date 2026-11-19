package knowledge_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	mediaField      = "mediaType"
	fileIDField     = "fileId"
	changesField    = "changes"
	contentField    = "content"
	drivePlace      = "Policies"
	warrantyFile    = "f-warranty"
	sizesFile       = "f-sizes"
	driveConnection = "drive"
	driveChanges    = "drive/list-changes"
	driveRead       = "drive/read-file"
	driveExport     = "drive/export-file"
	markdownType    = "text/markdown"
)

type driveFile struct {
	name, media, text string
	deleted           bool
}

// fakeDrive answers the source's tools from pages of files, failing a page or a call when told.
type fakeDrive struct {
	pages   [][]string
	files   map[string]driveFile
	failAt  string
	failErr error
	calls   []string
	exports int
}

func (d *fakeDrive) Call(_ context.Context, grant string, input map[string]any) (any, error) {
	d.calls = append(d.calls, grant)
	marker, _ := input["cursor"].(string)
	if d.failErr != nil && (d.failAt == "" || d.failAt == marker) {
		return nil, d.failErr
	}
	switch grant {
	case driveChanges:
		page := 0
		if strings.HasPrefix(marker, "p") {
			page = int(marker[1] - '0')
		}
		items := []any{}
		for _, id := range d.pages[page] {
			file := d.files[id]
			items = append(items, map[string]any{
				fileIDField: id, "removed": file.deleted, "title": file.name, "mime": file.media,
			})
		}
		answer := map[string]any{changesField: items}
		if page+1 < len(d.pages) {
			answer["nextCursor"] = "p" + string(rune('0'+page+1))
		} else {
			answer["newStart"] = "s1"
		}
		return answer, nil
	case driveExport:
		d.exports++
		id, _ := input[fileIDField].(string)
		return map[string]any{contentField: d.files[id].text, mediaField: input["mimeType"]}, nil
	default:
		id, _ := input[fileIDField].(string)
		return map[string]any{contentField: d.files[id].text, mediaField: d.files[id].media}, nil
	}
}

func driveAbility() connections.Source {
	return connections.Source{
		Server: "https://files.example",
		Changes: connections.SourceChanges{
			Tool: "list-changes", Marker: "cursor", Next: "nextCursor", Done: "newStart", Items: changesField,
			ID: fileIDField, Deleted: "removed", Name: "title", Media: "mime",
		},
		Read: connections.SourceRead{
			Tool: "read-file", ID: fileIDField, Body: contentField, Media: mediaField,
			Export: &connections.SourceExport{Tool: "export-file", ID: fileIDField, Type: "mimeType"},
		},
	}
}

func pickedSet() (*plan.Step, plan.KnowledgeSource) {
	set := policySet("")
	source := plan.KnowledgeSource{Kind: plan.SourceConnection, Connection: driveConnection, Location: drivePlace}
	set.Sources = append(set.Sources, source)
	return set, source
}

func driveFiles() map[string]driveFile {
	return map[string]driveFile{
		warrantyFile: {
			name: "warranty", media: "application/vnd.google-apps.document",
			text: "# Warranty\n\n## Soles\n\nSoles are covered for two years.\n",
		},
		sizesFile: {
			name: "sizes.md", media: markdownType, text: "# Sizes\n\n## Wide feet\n\nOrder half a size up for wide feet.\n",
		},
		"f-scan": {name: "receipt.pdf", media: "application/pdf", text: "%PDF"},
	}
}

func syncWith(
	t *testing.T, driver wire.Driver, set *plan.Step, readers ...knowledge.Reader,
) (knowledge.Planned, knowledge.Applied) {
	t.Helper()
	planned, err := knowledge.Plan(context.Background(), driver, set, readers, nil)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := planned.Apply(context.Background(), driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	return planned, applied
}

func TestFR9AConnectionSourceSyncsBesideTheFolderAndOneSearchFindsBoth(t *testing.T) {
	set, source := pickedSet()
	drive := &fakeDrive{pages: [][]string{{warrantyFile, sizesFile, "f-scan"}}, files: driveFiles()}
	driver := fake.New()
	markers := &knowledge.HeldMarkers{}
	readers := []knowledge.Reader{
		knowledge.Folder{FS: syncFolder(nil), Source: set.Sources[0]},
		knowledge.Connection{Source: source, Ability: driveAbility(), Caller: drive, Markers: markers},
	}
	planned, _ := syncWith(t, driver, set, readers...)
	if !slices.Contains(planned.Report.New, warrantyFile) || drive.exports != 1 {
		t.Fatalf("want the Google Doc exported and read, got %+v and %d exports", planned.Report, drive.exports)
	}
	if len(planned.Report.NotRead) != 1 || planned.Report.NotRead[0].Name != "receipt.pdf" {
		t.Fatalf("AC-10: want the PDF counted as not read, got %+v", planned.Report.NotRead)
	}
	query := knowledge.Query{Set: policiesSet, Question: "worn shoes soles covered"}
	passages, err := knowledge.Search(context.Background(), driver, query)
	if err != nil {
		t.Fatal(err)
	}
	bothSources(t, passages)
	keptMarker(t, markers, "s1")
}

func keptMarker(t *testing.T, markers knowledge.Markers, want string) {
	t.Helper()
	scope := wire.Scope{Tenant: knowledge.Tenant, Set: policiesSet, Source: drivePlace}
	if marker, _ := markers.Marker(context.Background(), scope); marker != want {
		t.Fatalf("want the marker %q kept after the apply, got %q", want, marker)
	}
}

func TestAC10ADocumentDeletedBetweenSyncsIsGoneAndAnUnlistedOneStays(t *testing.T) {
	set, source := pickedSet()
	set.Sources = set.Sources[1:]
	files := driveFiles()
	drive := &fakeDrive{pages: [][]string{{warrantyFile, sizesFile}}, files: files}
	driver := fake.New()
	reader := connectionOf(source, driveAbility(), drive)
	syncWith(t, driver, set, reader)
	gone := files[sizesFile]
	gone.deleted = true
	files[sizesFile] = gone
	drive.pages = [][]string{{sizesFile}}
	planned, applied := syncWith(t, driver, set, reader)
	if !slices.Equal(planned.Report.Deleted, []string{sizesFile}) || applied.Removed == 0 {
		t.Fatalf("want only the deleted document removed, got %+v", planned.Report)
	}
	held, _ := driver.ListDocuments(context.Background(), wire.Scope{Tenant: knowledge.Tenant, Set: policiesSet})
	if len(held) != 1 || held[0].Document != warrantyFile {
		t.Fatalf("want the unlisted document kept, got %+v", held)
	}
}

func TestAC10ARateLimitedOrSignedOutSourceIsNamedAsFailedAndTheFolderStillSyncs(t *testing.T) {
	for _, failure := range []error{
		errors.New("connection drive: the far side answered 429, rate limited, more times than the guard retries"),
		errors.New("the sign-in was refused or has expired: connection drive in .baori/connections.json was refused"),
	} {
		set, source := pickedSet()
		drive := &fakeDrive{pages: [][]string{{sizesFile}}, files: driveFiles(), failErr: failure}
		readers := []knowledge.Reader{
			knowledge.Folder{FS: syncFolder(nil), Source: set.Sources[0]},
			connectionOf(source, driveAbility(), drive),
		}
		planned, applied := syncWith(t, fake.New(), set, readers...)
		if applied.Outcome != knowledge.OutcomePartial || len(planned.Report.Failed) != 1 ||
			!strings.Contains(planned.Report.Failed[0].Reason, "connection drive") || len(planned.Report.New) != 2 {
			t.Fatalf("want the source failed by name and the folder synced, got %+v %+v", planned.Report, applied)
		}
	}
}

func TestAC35ASyncStoppedBetweenPagesResumesWithNothingMissedAndNothingTwice(t *testing.T) {
	set, source := pickedSet()
	set.Sources = set.Sources[1:]
	drive := &fakeDrive{
		pages: [][]string{{warrantyFile}, {sizesFile}}, files: driveFiles(),
		failAt: "p1", failErr: errors.New("connection drive: the call did not answer"),
	}
	driver := fake.New()
	markers := &knowledge.HeldMarkers{}
	reader := knowledge.Connection{Source: source, Ability: driveAbility(), Caller: drive, Markers: markers}
	_, first := syncWith(t, driver, set, reader)
	scope := wire.Scope{Tenant: knowledge.Tenant, Set: policiesSet, Source: drivePlace}
	if kept, _ := markers.Marker(context.Background(), scope); first.Outcome != knowledge.OutcomePartial || kept != "" {
		t.Fatalf("want a partial sync that keeps no marker, got %+v and %q", first, kept)
	}
	drive.failErr = nil
	syncWith(t, driver, set, reader)
	held, _ := driver.ListDocuments(context.Background(), scope)
	names := []string{}
	for _, ref := range held {
		names = append(names, ref.Document)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{sizesFile, warrantyFile}) {
		t.Fatalf("want each document once, got %v", names)
	}
}

func TestFR33AWholeListingDeletesWhatIsNoLongerListedAndALinkMarkerIsReadForItsToken(t *testing.T) {
	set, source := pickedSet()
	set.Sources = set.Sources[1:]
	ability := driveAbility()
	ability.Changes.Full, ability.Changes.Done = true, ""
	drive := &fakeDrive{pages: [][]string{{warrantyFile}, {sizesFile}}, files: driveFiles()}
	driver := fake.New()
	reader := knowledge.Connection{Source: source, Ability: ability, Caller: drive, Markers: &knowledge.HeldMarkers{}}
	syncWith(t, driver, set, reader)
	drive.pages = [][]string{{warrantyFile}}
	planned, _ := syncWith(t, driver, set, reader)
	if !slices.Equal(planned.Report.Deleted, []string{sizesFile}) {
		t.Fatalf("want the file no longer listed deleted, got %+v", planned.Report)
	}
	link := knowledge.Connection{Source: source, Ability: ability, Caller: linkCaller{}, Markers: &knowledge.HeldMarkers{}}
	listing, err := link.Read(context.Background(), set)
	if err != nil || len(listing.Docs) != 0 {
		t.Fatalf("want an empty listing, got %+v %v", listing, err)
	}
}

func bothSources(t *testing.T, passages []wire.Passage) {
	t.Helper()
	sources := map[string]bool{}
	for _, passage := range passages {
		sources[passage.Source.Name] = passage.Untrusted
	}
	if !sources[policyFolder] || !sources["drive/Policies"] {
		t.Fatalf("want untrusted passages of both sources, got %v", sources)
	}
}

type linkCaller struct{}

func (linkCaller) Call(_ context.Context, _ string, input map[string]any) (any, error) {
	if input["cursor"] == "abc" {
		return map[string]any{changesField: []any{}}, nil
	}
	link := "https://graph.example/delta?token=abc"
	return map[string]any{changesField: []any{map[string]any{fileIDField: ""}}, "nextCursor": link}, nil
}

func connectionOf(
	source plan.KnowledgeSource, ability connections.Source, caller knowledge.SourceCaller,
) knowledge.Connection {
	return knowledge.Connection{Source: source, Ability: ability, Caller: caller, Markers: &knowledge.HeldMarkers{}}
}

// placeCaller lists nothing and keeps each input it was given.
type placeCaller struct{ inputs []map[string]any }

func (p *placeCaller) Call(_ context.Context, _ string, input map[string]any) (any, error) {
	p.inputs = append(p.inputs, input)
	return map[string]any{changesField: []any{}}, nil
}

func TestAC5AChangesToolThatTakesTheSourcesPlaceIsAskedWithItOnEveryPage(t *testing.T) {
	set, source := pickedSet()
	ability := driveAbility()
	ability.Changes.Location = "folder"
	caller := &placeCaller{}
	if _, err := connectionOf(source, ability, caller).Read(context.Background(), set); err != nil {
		t.Fatal(err)
	}
	if len(caller.inputs) != 1 || caller.inputs[0]["folder"] != source.Location {
		t.Errorf("the changes tool was asked with %v", caller.inputs)
	}
}

func TestAC34MatchedReadsOnlyTheGivenDocumentsAndNeverListsTheSource(t *testing.T) {
	set, source := pickedSet()
	drive := &fakeDrive{files: driveFiles()}
	reader := knowledge.Connection{Source: source, Ability: driveAbility(), Caller: drive}
	listing, err := reader.Matched(context.Background(), set, []string{sizesFile})
	if err != nil || len(listing.Docs) != 1 || listing.Docs[0].Document != sizesFile {
		t.Fatalf("want only %s read, got %+v and %v", sizesFile, listing.Docs, err)
	}
	if slices.Contains(drive.calls, driveChanges) {
		t.Fatal("reading the matched documents listed the whole source")
	}
	drive.failErr = errors.New("down")
	if _, err := reader.Matched(context.Background(), set, []string{sizesFile}); err == nil {
		t.Fatal("a failed read gave no error")
	}
	reader.Source.DataClass = "public"
	set.DataClass = "personal"
	listing, err = reader.Matched(context.Background(), set, []string{sizesFile})
	if err != nil || len(listing.Refused) != 1 || len(listing.Docs) != 0 {
		t.Fatalf("want a looser source refused, got %+v and %v", listing, err)
	}
}
