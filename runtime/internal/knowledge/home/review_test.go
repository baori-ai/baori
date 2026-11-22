package home_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/home"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// @obligation AC-27
// TestALearnedDocumentWithNoStateWaits finds a learned document whose envelope lost its state out of every search,
// as waiting, while a person's document with no state reads as approved.
func TestALearnedDocumentWithNoStateWaits(t *testing.T) {
	ctx, fake := context.Background(), newS3()
	h := s3Home(fake)
	person := learned("person", "refund by hand", "")
	person.Provenance = hooks.Provenance{Origin: hooks.OriginPerson, WrittenBy: "lina"}
	for _, d := range []hooks.HomeDocument{learned("unsaid", "refund unsaid", ""), person} {
		if _, err := h.Store(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	got, err := home.Searcher{Home: h, Connection: "s3"}.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if err != nil || len(got) != 1 || got[0].Document != "person" {
		t.Fatalf("a learned document with no state was read: %+v %v", got, err)
	}
}

// @obligation AC-26
// TestADocumentTheGuardDidNotWriteIsSkippedAndLogged puts a JSON file a person wrote in a homed set's folder: the
// search answers the guard's documents and the log names the file, rather than every search failing.
func TestADocumentTheGuardDidNotWriteIsSkippedAndLogged(t *testing.T) {
	ctx, fake := context.Background(), newS3()
	var logged bytes.Buffer
	h := home.New(home.Config{
		Connection: "s3", Shape: home.S3{}, Caller: fake, Folders: map[string]string{setPolicies: folder},
		Tools: home.Tools{Store: toolPut, List: toolList, Update: toolPut, Read: toolGet},
		Log:   slog.New(slog.NewTextHandler(&logged, nil)),
	})
	if _, err := h.Store(ctx, learned("returns", "refund in thirty days", hooks.StateApproved)); err != nil {
		t.Fatal(err)
	}
	fake.objects[folder+"/readme.json"] = "# Policies, people keep notes here."
	got, err := home.Searcher{Home: h, Connection: "s3"}.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if err != nil || len(got) != 1 {
		t.Fatalf("the search beside a README gave %+v %v", got, err)
	}
	if !strings.Contains(logged.String(), "readme") {
		t.Errorf("the log does not name the skipped document: %s", logged.String())
	}
}

func about(name, body, kind, digest string) hooks.HomeDocument {
	d := learned(name, body, hooks.StateApproved)
	d.SubjectKind, d.SubjectDigest = kind, digest
	return d
}

// @obligation AC-25
// TestSubjectEraseEmptiesTheHomedDocumentsOfTheSubject keeps the subject in each envelope on S3 and Drive, then
// erases one subject: its documents keep no data or subject and no read finds them, another subject's stays.
func TestSubjectEraseEmptiesTheHomedDocumentsOfTheSubject(t *testing.T) {
	s3, drive := newS3(), newDrive()
	for name, h := range map[string]*home.Home{"s3": s3Home(s3), "drive": driveHome(drive)} {
		checkSubjectErased(t, name, h)
	}
	for key, text := range s3.objects {
		var written map[string]any
		if err := json.Unmarshal([]byte(text), &written); err != nil {
			t.Fatal(err)
		}
		erased := strings.HasSuffix(key, "/sara.json")
		if erased != (written["data"] == "" && written["subjectDigest"] == nil && written["erased"] == true) {
			t.Errorf("%s holds %v after the erase", key, written)
		}
	}
}

func checkSubjectErased(t *testing.T, name string, h *home.Home) {
	t.Helper()
	ctx := context.Background()
	for _, d := range []hooks.HomeDocument{
		about("sara", "refund for sara", "customer", "d-sara"), about("omar", "refund for omar", "customer", "d-omar"),
	} {
		if _, err := h.Store(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	if shown, err := h.Subject(ctx, setPolicies, "customer", "d-sara"); err != nil || len(shown) != 1 {
		t.Fatalf("%s: the subject's documents are %+v %v", name, shown, err)
	}
	if n, err := h.EraseSubject(ctx, setPolicies, "customer", "d-sara"); err != nil || n != 1 {
		t.Fatalf("%s: the erase gave %d %v", name, n, err)
	}
	checkNoneLeft(t, name, h)
	got, err := home.Searcher{Home: h, Connection: name}.Search(ctx, wire.Search{Set: setPolicies, Words: wordRefund})
	if err != nil || len(got) != 1 || got[0].Document != "omar" {
		t.Errorf("%s: after the erase the search gave %+v %v", name, got, err)
	}
}

func checkNoneLeft(t *testing.T, name string, h *home.Home) {
	t.Helper()
	ctx := context.Background()
	if shown, _ := h.Subject(ctx, setPolicies, "customer", "d-sara"); len(shown) != 0 {
		t.Errorf("%s: an erased subject still has %+v", name, shown)
	}
	if none, _ := h.Subject(ctx, setPolicies, "", ""); len(none) != 0 {
		t.Errorf("%s: an empty subject found %+v", name, none)
	}
}
