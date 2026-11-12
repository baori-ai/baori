package server_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/keys"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const subjectBody = `{"kind":"customer","id":"c-42"}`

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
