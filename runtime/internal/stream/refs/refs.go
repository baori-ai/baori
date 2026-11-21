// Package refs keeps the event bodies the reference rule took out of a run's stream and serves each one at its href,
// /api/runs/{runId}/refs/{sha256}, behind the same run permission check as the event stream.
package refs

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/stream"
)

// DefaultBytes is how many bytes of referenced bodies a store keeps before it forgets the oldest. A body forgotten is
// put back the next time its event is replayed, since replay reduces the same body to the same reference.
const DefaultBytes = 64 << 20

// Pattern is where Handler is mounted.
const Pattern = "GET /api/runs/{id}/refs/{sha256}"

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type key struct{ run, sum string }

// Store keeps referenced bodies in memory, by run and sha256, up to a number of bytes.
type Store struct {
	mu    sync.Mutex
	most  int
	held  int
	order []key
	kept  map[key][]byte
}

var _ stream.RefStore = (*Store)(nil)

// New returns an empty store that keeps at most the given number of bytes, DefaultBytes when zero.
func New(most int) *Store {
	if most <= 0 {
		most = DefaultBytes
	}
	return &Store{most: most, kept: map[key][]byte{}}
}

// PutRef keeps a body under its run and sha256, forgetting the oldest bodies while the store is over its bytes.
func (s *Store) PutRef(run string, _ int64, sum string, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key{run, sum}
	if _, found := s.kept[k]; found {
		return nil
	}
	s.kept[k] = append([]byte(nil), body...)
	s.order = append(s.order, k)
	s.held += len(body)
	for s.held > s.most && len(s.order) > 1 {
		oldest := s.order[0]
		s.order = s.order[1:]
		s.held -= len(s.kept[oldest])
		delete(s.kept, oldest)
	}
	return nil
}

// Ref gives the body kept under a run and sha256.
func (s *Store) Ref(run, sum string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, found := s.kept[key{run, sum}]
	return body, found
}

// Allow says whether the caller of a request may read a run, the check the event stream makes.
type Allow func(r *http.Request, runID string) bool

// Handler serves a referenced body. A caller without permission on the run is refused before the store is read, so
// a refusal says nothing of whether the body exists.
func Handler(store *Store, allow Allow) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		run, sum := r.PathValue("id"), r.PathValue("sha256")
		if !digest.MatchString(sum) {
			refuse(w, http.StatusBadRequest, "a reference is named by the lowercase hex sha256 of its body")
			return
		}
		if allow == nil || !allow(r, run) {
			refuse(w, http.StatusForbidden, "this caller may not read this run")
			return
		}
		body, found := store.Ref(run, sum)
		if !found {
			refuse(w, http.StatusNotFound, "this reference is not kept; read the run again from its status address")
			return
		}
		w.Header().Set("Content-Type", stream.RefMediaType)
		w.Header().Set("Cache-Control", "private, max-age=3600, immutable")
		_, _ = w.Write(body)
	})
}

func refuse(w http.ResponseWriter, status int, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": sentence})
}
