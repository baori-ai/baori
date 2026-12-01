package subjects_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const (
	learnedOnce  = "learned-topic-first"
	learnedTwice = "learned-topic-second"
	corrected    = "corrected-topic"
	topicRecord  = hookscheck.Notes + "." + topic
)

// learnedTwiceAbout writes a learned entry about c-42 twice through the hooks layer, so its version table keeps both
// earlier texts.
func learnedTwiceAbout(t *testing.T, layer *hooks.Hooked) memwire.Key {
	t.Helper()
	key := hookscheck.KeyOf(c42)
	for i, text := range []string{learnedOnce, learnedTwice} {
		put := memwire.Put{Key: key, Expected: i, Body: hookscheck.Body(text)}
		if _, err := layer.Put(context.Background(), put, hookscheck.Learned(hooks.StateApproved)); err != nil {
			t.Fatal(err)
		}
	}
	return key
}

// runDatabaseHolds says whether a text is in a memory record about the subject or in any kept entry version.
func runDatabaseHolds(t *testing.T, s *sqlstore.Store, key memwire.Key, text string) bool {
	t.Helper()
	ctx := context.Background()
	records, err := s.Memory("run-database").ListSubject(ctx, memwire.Subject{
		Tenant: key.Tenant, SubjectKind: key.SubjectKind, SubjectDigest: key.SubjectDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	seen := []string{string(data)}
	db, _, q := s.TableParts()
	rows, err := db.QueryContext(ctx, q(`SELECT body FROM entry_versions`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, body)
	}
	return strings.Contains(strings.Join(seen, "\n"), text)
}

// @obligation AC-36
// TestCorrectOfALearnedEntryKeepsNoOlderVersionText corrects an entry the learning hooks versioned twice: the new
// text is read back, neither earlier text is in a memory record or an entry version, and the same correction again
// gives the same answer.
func TestCorrectOfALearnedEntryKeepsNoOlderVersionText(t *testing.T) {
	layer, s, service := partStores(t)
	key := learnedTwiceAbout(t, layer)
	if !runDatabaseHolds(t, s, key, learnedOnce) || !runDatabaseHolds(t, s, key, learnedTwice) {
		t.Fatal("the learned texts were never kept")
	}
	first := correctOn(t, service, correctBody(topicRecord, corrected))
	second := correctOn(t, service, correctBody(topicRecord, corrected))
	if first.Code != http.StatusOK || first.Body.String() != second.Body.String() {
		t.Fatalf("first %d %s, second %d %s", first.Code, first.Body, second.Code, second.Body)
	}
	shown, err := service.Show(context.Background(), subjects.Asked{Kind: hookscheck.Customer, ID: c42})
	if err != nil || len(shown.Records) != 1 || shown.Records[0].Fields[topic] != corrected {
		t.Fatalf("read back %+v (%v)", shown.Records, err)
	}
	for _, old := range []string{learnedOnce, learnedTwice} {
		if runDatabaseHolds(t, s, key, old) {
			t.Errorf("the old text %s is still kept", old)
		}
	}
}

// forgetFails is an entry versions part whose forgetting fails until it is mended.
type forgetFails struct {
	broken *bool
}

func (forgetFails) Name() string { return "failing versions" }

func (forgetFails) Show(context.Context, string, string, string) ([]map[string]any, error) {
	return nil, nil
}

func (forgetFails) Erase(context.Context, string, string, string) (int, error) { return 0, nil }

func (f forgetFails) EraseEntry(context.Context, hooks.EntryRef) (int, error) {
	if *f.broken {
		return 0, errBroken
	}
	return 1, nil
}

// TestACorrectionWhoseVersionsCannotBeForgottenFailsAndFinishesWhenSentAgain answers a failure to forget the older
// versions with a sentence, and the same correction sent again once the part works finishes it.
func TestACorrectionWhoseVersionsCannotBeForgottenFailsAndFinishesWhenSentAgain(t *testing.T) {
	layer, _, service := partStores(t)
	learnedTwiceAbout(t, layer)
	broken := true
	service.Parts = append(service.Parts, forgetFails{broken: &broken})
	if _, err := service.Correct(context.Background(), subjects.Correction{
		Kind: hookscheck.Customer, ID: c42, Record: topicRecord, Text: corrected, Who: privacy,
	}); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), "send the correction again") {
		t.Fatalf("a failing part gave %v", err)
	}
	broken = false
	answer := correctOn(t, service, correctBody(topicRecord, corrected))
	if answer.Code != http.StatusOK {
		t.Fatalf("the correction sent again gave %d %s", answer.Code, answer.Body)
	}
}
