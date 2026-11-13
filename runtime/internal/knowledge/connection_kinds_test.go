package knowledge_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/notion"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

type callerFunc func(grant string, input map[string]any) (any, error)

func (f callerFunc) Call(_ context.Context, grant string, input map[string]any) (any, error) {
	return f(grant, input)
}

const (
	itemsField   = "value"
	deltaLink    = "@odata.deltaLink"
	idField      = "id"
	gonePolicy   = "old-returns"
	keptPolicy   = "returns"
	folderEntry  = "folder"
	deletedKey   = "deleted"
	typeKey      = "type"
	nameKey      = "name"
	driveIDField = "drive_id"
)

func deltaAbility() connections.Source {
	return connections.Source{
		Server: "https://graph.example",
		Changes: connections.SourceChanges{
			Tool: "list-changes", Marker: "token", Next: "@odata.nextLink", Done: deltaLink, Items: itemsField,
			ID: idField, Deleted: deletedKey, Name: nameKey,
		},
		Read: connections.SourceRead{Tool: "read-file", ID: idField, Location: driveIDField},
	}
}

func wholeWithFacet(t *testing.T, listing knowledge.Listing) {
	t.Helper()
	if listing.Incremental || len(listing.Docs) != 1 || !slices.Equal(listing.Deleted, []string{gonePolicy}) {
		t.Fatalf("want a whole listing with the facet withdrawn, got %+v", listing)
	}
	if len(listing.NotRead) != 1 || listing.NotRead[0].Name != drivePlace {
		t.Fatalf("want the entry the source would not give counted as not read, got %+v", listing.NotRead)
	}
}

func deltaCaller(asked *[]string) callerFunc {
	return callerFunc(func(grant string, input map[string]any) (any, error) {
		token, _ := input["token"].(string)
		*asked = append(*asked, grant+" "+token)
		switch {
		case grant == driveRead && input[idField] == folderEntry:
			return nil, fmt.Errorf("connection drive: %w", connector.ErrNotGiven)
		case grant == driveRead && input[driveIDField] != drivePlace:
			return nil, errors.New("the read was not given the drive")
		case grant == driveRead:
			return map[string]any{contentField: "# Returns\n\nWithin thirty days.\n", mediaField: markdownType}, nil
		case token == "stale":
			return nil, fmt.Errorf("connection drive: %w", connector.ErrGone)
		}
		return map[string]any{itemsField: []any{
			map[string]any{idField: keptPolicy, nameKey: "returns.md"},
			map[string]any{idField: gonePolicy, deletedKey: map[string]any{"state": "deleted"}},
			map[string]any{idField: folderEntry, nameKey: drivePlace},
		}, deltaLink: "https://graph.example/delta?token=fresh"}, nil
	})
}

func TestAC10AForgottenDeltaMarkerStartsAWholeResyncAndTheDeletedFacetIsAWithdrawal(t *testing.T) {
	set, source := pickedSet()
	var asked []string
	caller := deltaCaller(&asked)
	markers := &knowledge.HeldMarkers{}
	scope := wire.Scope{Tenant: knowledge.Tenant, Set: set.Set, Source: source.Location}
	_ = markers.KeepMarker(context.Background(), scope, "stale")
	reader := knowledge.Connection{Source: source, Ability: deltaAbility(), Caller: caller, Markers: markers}
	listing, err := reader.Read(context.Background(), set)
	if err != nil {
		t.Fatal(err)
	}
	wholeWithFacet(t, listing)
	if listing.Marker == nil || listing.Marker.Marker != "fresh" || asked[0] != "drive/list-changes stale" ||
		asked[1] != "drive/list-changes " {
		t.Fatalf("want the stale marker tried, then the start, keeping the new marker, got %v %+v", asked,
			listing.Marker)
	}
}

func TestTD01M7ASCN1F8NNZBBJSJXGPG9BMAFolderItemTheReadRefusesIsCountedAsNotRead(t *testing.T) {
	set, source := pickedSet()
	var asked []string
	reader := connectionOf(source, deltaAbility(), deltaCaller(&asked))
	listing, err := reader.Read(context.Background(), set)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.NotRead) != 1 || listing.NotRead[0].Name != drivePlace || len(listing.Docs) != 1 {
		t.Fatalf("want the folder counted as not read and the file read, got %+v", listing)
	}
}

func TestAC10AForgottenMarkerOnTheFirstSyncIsAFailure(t *testing.T) {
	set, source := pickedSet()
	caller := callerFunc(func(string, map[string]any) (any, error) {
		return nil, fmt.Errorf("connection drive: %w", connector.ErrGone)
	})
	reader := connectionOf(source, deltaAbility(), caller)
	if _, err := reader.Read(context.Background(), set); err == nil {
		t.Fatal("want a gone answer with no marker given to fail the source")
	}
}

func TestFR33ANotionPageIsReadFromItsBlockListAsPassages(t *testing.T) {
	set, source := pickedSet()
	ability := deltaAbility()
	ability.Changes.Full = true
	ability.Read.Body, ability.Read.Media = "results", typeKey
	caller := callerFunc(func(grant string, _ map[string]any) (any, error) {
		if grant == driveRead {
			return map[string]any{typeKey: notion.MediaBlocks, "results": []any{
				map[string]any{typeKey: "heading_1", "heading_1": richText("Returns")},
				map[string]any{typeKey: "paragraph", "paragraph": richText("Within thirty days.")},
			}}, nil
		}
		return map[string]any{itemsField: []any{map[string]any{idField: keptPolicy, deletedKey: false}}}, nil
	})
	listing, err := connectionOf(source, ability, caller).Read(context.Background(), set)
	if err != nil || len(listing.Docs) != 1 {
		t.Fatalf("want the page read, got %+v %v", listing, err)
	}
	if text := listing.Docs[0].Passages[0].Text; !strings.Contains(text, "Within thirty days.") {
		t.Fatalf("want the paragraph in a passage, got %q", text)
	}
}

func richText(text string) map[string]any {
	return map[string]any{"rich_text": []any{map[string]any{"plain_text": text}}}
}

type brokenMarkers struct{}

func (brokenMarkers) Marker(context.Context, wire.Scope) (string, error) {
	return "", errors.New("store down")
}

func (brokenMarkers) KeepMarker(context.Context, wire.Scope, string) error {
	return errors.New("store down")
}

func TestAC35AMarkerTheStoreCannotGiveOrKeepFailsTheSourceByName(t *testing.T) {
	set, source := pickedSet()
	caller := callerFunc(func(string, map[string]any) (any, error) { return map[string]any{}, nil })
	reader := knowledge.Connection{Source: source, Ability: deltaAbility(), Caller: caller, Markers: brokenMarkers{}}
	if _, err := reader.Read(context.Background(), set); err == nil || !strings.Contains(err.Error(), drivePlace) {
		t.Fatalf("want the marker failure named, got %v", err)
	}
	keep := &knowledge.MarkerToKeep{Markers: brokenMarkers{}, Scope: wire.Scope{Source: drivePlace}, Marker: "m"}
	if err := keep.Keep(context.Background()); err == nil || !strings.Contains(err.Error(), drivePlace) {
		t.Fatalf("want the keep failure named, got %v", err)
	}
	var none *knowledge.MarkerToKeep
	if err := none.Keep(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAC10AReadThatFailsStopsTheSourceAndABodyOfNoTextIsEmpty(t *testing.T) {
	set, source := pickedSet()
	listed := map[string]any{itemsField: []any{map[string]any{idField: keptPolicy}}}
	failing := callerFunc(func(grant string, _ map[string]any) (any, error) {
		if grant == driveRead {
			return nil, errors.New("connection drive: the far side answered 500")
		}
		return listed, nil
	})
	if _, err := connectionOf(source, deltaAbility(), failing).Read(context.Background(), set); err == nil {
		t.Fatal("want a failed read to stop the source")
	}
	numbered := callerFunc(func(grant string, _ map[string]any) (any, error) {
		if grant == driveRead {
			return map[string]any{contentField: 7, mediaField: markdownType}, nil
		}
		return listed, nil
	})
	listing, err := connectionOf(source, deltaAbility(), numbered).Read(context.Background(), set)
	if err != nil || len(listing.Docs)+len(listing.NotRead)+len(listing.Refused) != 1 {
		t.Fatalf("want the one document accounted for, got %+v %v", listing, err)
	}
}

func TestFR33ADeltaLinkCarryingItsTokenInThePathIsReadForTheToken(t *testing.T) {
	set, source := pickedSet()
	links := []string{
		"https://graph.example/v1.0/drives/d/root/delta(token='next-1')",
		"https://graph.example/v1.0/drives/d/root/delta(token=done-1)",
	}
	var asked []any
	caller := callerFunc(func(_ string, input map[string]any) (any, error) {
		asked = append(asked, input["token"])
		if input["token"] == nil {
			return map[string]any{itemsField: []any{map[string]any{idField: ""}}, "@odata.nextLink": links[0]}, nil
		}
		return map[string]any{itemsField: []any{}, deltaLink: links[1]}, nil
	})
	listing, err := connectionOf(source, deltaAbility(), caller).Read(context.Background(), set)
	if err != nil || listing.Marker == nil || listing.Marker.Marker != "done-1" || asked[1] != "next-1" {
		t.Fatalf("want the tokens read from the paths, got %v %+v %v", asked, listing.Marker, err)
	}
}
