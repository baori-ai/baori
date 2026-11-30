package subjects_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const (
	oldAddress = "old.address@example.com"
	newAddress = "new.address@example.com"
	emailField = "customer-notes.email"
	privacy    = "key:privacy"
	billing    = "billing"
	email      = "email"
	noSuch     = "not a memory record"
	correcting = "correct"
	topic      = "lastTopic"
)

// correctBody is a correction of a record about c-42.
func correctBody(record, text string) string {
	return `{"kind":"customer","id":"c-42","record":"` + record + `","text":"` + text + `"}`
}

// correctOn posts a correction to the subject routes as a caller holding personal-data.
func correctOn(t *testing.T, service *subjects.Service, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("POST /api/subjects/{action}", subjects.Handler(service, func(*http.Request) (string, bool) {
		return privacy, true
	}))
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/api/subjects/"+correcting, bytes.NewBufferString(body)))
	return answer
}

// everyStoreHolds says whether the old text is anywhere the guard keeps a subject: the memory records as stored and
// as opened, the runs and their events, and the knowledge documents.
func (k kept) everyStoreHolds(t *testing.T, text string) bool {
	t.Helper()
	subject := mwire.Subject{
		Tenant: memory.DefaultTenant, SubjectKind: customer,
		SubjectDigest: memory.Digest(k.service.Memory.Key, customer, c42),
	}
	stored, err := k.service.Memory.Driver.ListSubject(context.Background(), subject)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := k.service.Show(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if err != nil {
		t.Fatal(err)
	}
	seen := []any{stored, shown}
	for _, id := range []string{runID, other} {
		run, _, _ := k.runs.LoadRun(id)
		found, _ := k.runs.Events(id, 0)
		seen = append(seen, run, found)
	}
	data, err := json.Marshal(seen)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(data), text)
}

// @obligation AC-36
func TestCorrectReplacesAMemoryRecordAndKeepsNoOldValue(t *testing.T) {
	k := keptAbout(t)
	k.remember(t, map[string]any{email: oldAddress, topic: billing})
	if !k.everyStoreHolds(t, oldAddress) {
		t.Fatal("the old text was never kept")
	}
	first := correctOn(t, k.service, correctBody(emailField, newAddress))
	second := correctOn(t, k.service, correctBody(emailField, newAddress))
	if first.Code != http.StatusOK || first.Body.String() != second.Body.String() {
		t.Fatalf("first %d %s, second %d %s", first.Code, first.Body, second.Code, second.Body)
	}
	if !strings.Contains(first.Body.String(), `"corrected":"`+emailField+`"`) {
		t.Fatalf("answer %s", first.Body)
	}
	shown, err := k.service.Show(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if err != nil {
		t.Fatal(err)
	}
	if len(shown.Records) != 1 || shown.Records[0].Fields[email] != newAddress ||
		shown.Records[0].Fields[topic] != billing {
		t.Fatalf("read back %+v", shown.Records)
	}
	if k.everyStoreHolds(t, oldAddress) {
		t.Fatal("the old text is still kept")
	}
}

// @obligation AC-37
func TestCorrectIsAuditedWithoutValues(t *testing.T) {
	k := keptAbout(t)
	k.remember(t, map[string]any{email: oldAddress, topic: billing})
	var audit bytes.Buffer
	k.service.Audit = slog.New(slog.NewJSONHandler(&audit, nil))
	if answer := correctOn(t, k.service, correctBody(emailField, newAddress)); answer.Code != http.StatusOK {
		t.Fatalf("correct %d %s", answer.Code, answer.Body)
	}
	rows := strings.Split(strings.TrimSpace(audit.String()), "\n")
	if len(rows) != 1 {
		t.Fatalf("audit rows %q", rows)
	}
	auditedWithoutValues(t, rows[0])
}

// auditedWithoutValues checks one audit row of a correction: action, who and when, and no text or subject id.
func auditedWithoutValues(t *testing.T, line string) {
	t.Helper()
	var row map[string]any
	if err := json.Unmarshal([]byte(line), &row); err != nil {
		t.Fatal(err)
	}
	if row["msg"] != subjects.AuditMessage || row["action"] != correcting || row["who"] != privacy ||
		row["at"] != nowOf().Format("2006-01-02T15:04:05Z07:00") || row["done"] != true {
		t.Fatalf("audit row %v", row)
	}
	for _, value := range []string{oldAddress, newAddress, c42} {
		if strings.Contains(line, value) {
			t.Fatalf("the audit row holds %s: %s", value, line)
		}
	}
}

// @obligation AC-38
func TestCorrectRefusesBadBodiesAndNeverMovesARecord(t *testing.T) {
	k := keptAbout(t)
	elsewhere := k.recordAbout(t, "c-43", "other-notes", map[string]any{email: oldAddress})
	before := k.subjectRecords(t, c42)
	for _, c := range []struct {
		name, body string
		want       int
		sentence   string
	}{
		{"oversized", correctBody(emailField, strings.Repeat("a", 5000)), http.StatusBadRequest, "larger than 4 KiB"},
		{
			"unknown field", `{"kind":"customer","id":"c-42","record":"customer-notes.email","text":"x","subject":"c-43"}`,
			http.StatusBadRequest, "nothing else",
		},
		{
			"unknown kind", `{"kind":"planet","id":"c-42","record":"customer-notes.email","text":"x"}`,
			http.StatusNotFound, "not a memory record about this subject",
		},
		{"non-memory record", correctBody(runID, "x"), http.StatusBadRequest, subjects.NotMemory},
		{"marker", correctBody(memory.MarkerMemory, "x"), http.StatusBadRequest, subjects.NotMemory},
		{"another subject", correctBody("other-notes.email", "x"), http.StatusNotFound, noSuch},
		{"missing field", correctBody("customer-notes.phone", "x"), http.StatusNotFound, noSuch},
		{"no text", correctBody(emailField, " "), http.StatusBadRequest, "its new text"},
	} {
		answer := correctOn(t, k.service, c.body)
		if answer.Code != c.want || !strings.Contains(answer.Body.String(), c.sentence) {
			t.Fatalf("%s: %d %s", c.name, answer.Code, answer.Body)
		}
	}
	after := k.subjectRecords(t, c42)
	if !bytes.Equal(before, after) {
		t.Fatalf("the records of c-42 changed:\n%s\n%s", before, after)
	}
	if again := k.subjectRecords(t, "c-43"); !bytes.Equal(elsewhere, again) {
		t.Fatalf("the record of c-43 changed:\n%s\n%s", elsewhere, again)
	}
}
