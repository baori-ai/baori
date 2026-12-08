package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/keys"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const subjectBody = `{"kind":"customer","id":"c-42"}`

func subjectActions() []string {
	return []string{"show", "erase"}
}

// personalDataKeys writes a keys file holding a key with refund:run, one with operator and one with personal-data.
func personalDataKeys(t *testing.T, folder string) (string, testKeys, string) {
	t.Helper()
	made, privacy := testKeys{refundOnly: freshKey(), ops: freshKey()}, freshKey()
	line := func(name, value, permission string) string {
		return `{"name":"` + name + `","hash":"` + keys.Hash(value) + `","permissions":["` + permission + `"]}`
	}
	text := `{"keys":[` + line("refund-only", made.refundOnly, "refund:run") + "," + line("ops", made.ops, "operator") +
		"," + line("privacy", privacy, keys.PersonalData) + `]}`
	path := filepath.Join(folder, "keys.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, made, privacy
}

// subjectSite is a guard serving the subject routes over a fake memory store, live or on fakes.
func subjectSite(t *testing.T, keyPath string, live bool, audit *bytes.Buffer) *site {
	t.Helper()
	return newSiteWith(t, func(options *server.Options) {
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter(), Live: live}
		options.Subjects = &subjects.Service{
			Store: options.Store, Memory: &memorystep.Store{Driver: memoryfake.New(), Key: []byte("session key")},
		}
		if audit != nil {
			options.Subjects.Audit = slog.New(slog.NewJSONHandler(audit, nil))
		}
	})
}

// @obligation AC-35
func TestTheGuardGivesTheSubjectRoutesToPersonalDataAndTheDevKeyInFakesOnly(t *testing.T) {
	keyPath, made, privacy := personalDataKeys(t, t.TempDir())
	live := subjectSite(t, keyPath, true, nil)
	fakes := subjectSite(t, keyPath, false, nil)
	correct := `{"kind":"customer","id":"c-42","record":"customer-notes.lastTopic","text":"refunds"}`
	const correcting = "correct"
	for _, action := range []string{"show", "erase", correcting} {
		body := map[bool]string{true: correct, false: subjectBody}[action == correcting]
		refused := live.fetch(http.MethodPost, "/api/subjects/"+action, made.ops, body)
		expect(t, action+" by an operator key", refused.status, http.StatusForbidden)
		expect(t, action+" refusal sentence", strings.Contains(refused.body, subjects.Refused), true)
		want := map[bool]int{true: http.StatusNotFound, false: http.StatusOK}[action == correcting]
		expect(t, action+" by a personal-data key", live.fetch(http.MethodPost, "/api/subjects/"+action, privacy,
			body).status, want)
		expect(t, action+" by the dev key in fakes", fakes.fetch(http.MethodPost, "/api/subjects/"+action,
			keys.DevKey, body).status, want)
		expect(t, action+" by the dev key live", live.fetch(http.MethodPost, "/api/subjects/"+action, keys.DevKey,
			body).status, http.StatusUnauthorized)
	}
}

func TestMemoryRule13TheSubjectRoutesTakeOnlyAPersonalDataKey(t *testing.T) {
	keyPath, made, privacy := personalDataKeys(t, t.TempDir())
	s := subjectSite(t, keyPath, true, nil)
	expect(t, "show by a personal-data key", s.fetch(http.MethodPost, "/api/subjects/show", privacy,
		subjectBody).status, http.StatusOK)
	expect(t, "erase by a named key", s.fetch(http.MethodPost, "/api/subjects/erase", made.refundOnly,
		subjectBody).status, http.StatusForbidden)
	expect(t, "show with no key", s.fetch(http.MethodPost, "/api/subjects/show", "", subjectBody).status,
		http.StatusUnauthorized)
}

func TestAc69ShowAndEraseRefuseANonAdminKeyAndAuditEachRunByTheDigestOnly(t *testing.T) {
	keyPath, made, privacy := personalDataKeys(t, t.TempDir())
	var audit bytes.Buffer
	key := []byte("session key")
	s := subjectSite(t, keyPath, true, &audit)
	for _, action := range subjectActions() {
		refused := s.fetch(http.MethodPost, "/api/subjects/"+action, made.refundOnly, subjectBody)
		expect(t, action+" by a key without personal-data", refused.status, http.StatusForbidden)
		expect(t, action+" refusal sentence", strings.Contains(refused.body, subjects.Refused), true)
	}
	expect(t, "audit records of refused calls", audit.Len(), 0)
	for _, action := range subjectActions() {
		expect(t, action+" by a personal-data key", s.fetch(http.MethodPost, "/api/subjects/"+action, privacy,
			subjectBody).status, http.StatusOK)
	}
	records := strings.Split(strings.TrimSpace(audit.String()), "\n")
	expect(t, "audit records", len(records), 2)
	digest := memorytest.Digest(t, key, "customer", "c-42")
	for i, action := range subjectActions() {
		var record map[string]any
		if err := json.Unmarshal([]byte(records[i]), &record); err != nil {
			t.Fatal(err)
		}
		expect(t, "the audit message", record["msg"], any(subjects.AuditMessage))
		expect(t, "the action", record["action"], any(action))
		expect(t, "who asked", record["who"], any("key:privacy"))
		expect(t, "the digest", record["subjectDigest"], any(digest))
		expect(t, "done", record["done"], any(true))
		expect(t, "the id in clear", strings.Contains(records[i], "c-42"), false)
	}
}
