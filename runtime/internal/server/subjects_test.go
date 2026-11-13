package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const subjectBody = `{"kind":"customer","id":"c-42"}`

func subjectActions() []string {
	return []string{"show", "erase"}
}

func TestMemoryRule13TheSubjectRoutesTakeOnlyAnOperatorKey(t *testing.T) {
	folder := t.TempDir()
	keyPath, made := keysFile(t, folder)
	s := newSiteWith(t, func(options *server.Options) {
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter(), Live: true}
		options.Subjects = &subjects.Service{
			Store: options.Store, Memory: &memorystep.Store{Driver: memoryfake.New(), Key: []byte("session key")},
		}
	})
	expect(t, "show by an operator key", s.fetch(http.MethodPost, "/api/subjects/show", made.ops, subjectBody).status,
		http.StatusOK)
	expect(t, "erase by a named key", s.fetch(http.MethodPost, "/api/subjects/erase", made.refundOnly,
		subjectBody).status, http.StatusForbidden)
	expect(t, "show with no key", s.fetch(http.MethodPost, "/api/subjects/show", "", subjectBody).status,
		http.StatusUnauthorized)
}

func TestAc69ShowAndEraseRefuseANonAdminKeyAndAuditEachRunByTheDigestOnly(t *testing.T) {
	folder := t.TempDir()
	keyPath, made := keysFile(t, folder)
	var audit bytes.Buffer
	key := []byte("session key")
	s := newSiteWith(t, func(options *server.Options) {
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter(), Live: true}
		options.Subjects = &subjects.Service{
			Store: options.Store, Memory: &memorystep.Store{Driver: memoryfake.New(), Key: key},
			Audit: slog.New(slog.NewJSONHandler(&audit, nil)),
		}
	})
	for _, action := range subjectActions() {
		refused := s.fetch(http.MethodPost, "/api/subjects/"+action, made.refundOnly, subjectBody)
		expect(t, action+" by a key without operator", refused.status, http.StatusForbidden)
		expect(t, action+" refusal sentence", strings.Contains(refused.body, subjects.Refused), true)
	}
	expect(t, "audit records of refused calls", audit.Len(), 0)
	for _, action := range subjectActions() {
		expect(t, action+" by an operator key", s.fetch(http.MethodPost, "/api/subjects/"+action, made.ops,
			subjectBody).status, http.StatusOK)
	}
	records := strings.Split(strings.TrimSpace(audit.String()), "\n")
	expect(t, "audit records", len(records), 2)
	digest := memory.Digest(key, "customer", "c-42")
	for i, action := range subjectActions() {
		var record map[string]any
		if err := json.Unmarshal([]byte(records[i]), &record); err != nil {
			t.Fatal(err)
		}
		expect(t, "the audit message", record["msg"], any(subjects.AuditMessage))
		expect(t, "the action", record["action"], any(action))
		expect(t, "who asked", record["who"], any("key:ops"))
		expect(t, "the digest", record["subjectDigest"], any(digest))
		expect(t, "done", record["done"], any(true))
		expect(t, "the id in clear", strings.Contains(records[i], "c-42"), false)
	}
}
