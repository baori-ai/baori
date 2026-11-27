package golive

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// TestAStoreThatCannotBeReadIsA500 proves a broken state file answers a 500 page and refuses every store call.
func TestAStoreThatCannotBeReadIsA500(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(r.store.path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantPage(t, r.get(digestA), http.StatusInternalServerError)
	ctx := context.Background()
	if r.store.Wait(ctx, production, digestA) == nil || r.store.Confirm(ctx, seams.Confirmation{}) == nil {
		t.Fatal("got a write over a broken state")
	}
	if _, _, err := r.store.Waiting(ctx, digestA); err == nil {
		t.Fatal("got a read over a broken state")
	}
	wantPage(t, r.post("/_baori/v1/go-live/"+digestA, r.answered(seams.PurposeGoLive, digestA, digestA, credential)),
		http.StatusInternalServerError)
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0o600)
	if _, err := Open(file); err == nil {
		t.Fatal("got a store under a file")
	}
}

// TestTheStoreKeepsItsNewestConfirmations proves the store keeps at most keepConfirmed confirmations, the newest,
// and that a store whose folder went away refuses to write.
func TestTheStoreKeepsItsNewestConfirmations(t *testing.T) {
	store, _ := Open(t.TempDir())
	ctx := context.Background()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range keepConfirmed + 1 {
		digest := "sha256:" + strings.Repeat("0", 60) + hex.EncodeToString([]byte{byte(i >> 8), byte(i)})
		_ = store.Wait(ctx, "env-"+digest[len(digest)-4:], digest)
		if err := store.Confirm(ctx, seams.Confirmation{ReleaseDigest: digest, At: start.Add(time.Duration(i))}); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := store.load()
	if len(st.Confirmed) != keepConfirmed {
		t.Fatalf("got %d confirmations, want %d", len(st.Confirmed), keepConfirmed)
	}
	if _, ok := st.Confirmed["sha256:"+strings.Repeat("0", 60)+"0000"]; ok {
		t.Fatal("got the oldest confirmation kept")
	}
	_ = os.RemoveAll(filepath.Dir(store.path))
	if err := store.Wait(ctx, production, digestA); err == nil {
		t.Fatal("got a write into a folder that is gone")
	}
}

// racing waits but loses the confirmation to a newer release, or cannot write it.
type racing struct {
	*Store
	err error
}

func (r racing) Confirm(context.Context, seams.Confirmation) error { return r.err }

// TestFormsThatDoNotParseOrLoseTheRaceAreRefused proves a form over the limit with no length is body-too-large, a
// form that does not parse is passkey-refused, a release replaced while confirming is golive-not-waiting and a store
// that cannot write is a 500.
func TestFormsThatDoNotParseOrLoseTheRaceAreRefused(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/go-live/" + digestA
	long := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path,
		strings.NewReader(strings.Repeat("a", int(chain.PageMaxBody)+1)))
	long.Header.Set("Content-Type", formType)
	long.ContentLength = -1
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, long)
	wantPage(t, answer, http.StatusRequestEntityTooLarge, `data-code="body-too-large"`)
	bad := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader("%zz"))
	bad.Header.Set("Content-Type", formType)
	answer = httptest.NewRecorder()
	r.h.ServeHTTP(answer, bad)
	wantPage(t, answer, http.StatusBadRequest, `data-code="passkey-refused"`)
	for err, status := range map[error]int{seams.ErrNotFound: http.StatusConflict, errors.New("disk"): 500} {
		r.h = NewHandler(Options{
			Confirmations: racing{Store: r.store, err: err}, Passkeys: r.passkeys,
			Now: r.clock.Now, Limiter: chain.NewLimiter(r.clock),
		})
		wantPage(t, r.post(path, r.answered(seams.PurposeGoLive, digestA, digestA, credential)), status)
	}
}

// TestTheStoreReadsAnEmptyStateAndWaitsOnce proves a state file with no maps reads as empty and waiting the same
// release twice writes nothing new.
func TestTheStoreReadsAnEmptyStateAndWaitsOnce(t *testing.T) {
	store, _ := Open(t.TempDir())
	_ = os.WriteFile(store.path, []byte("{}"), 0o600)
	ctx := context.Background()
	if err := store.Wait(ctx, production, digestA); err != nil {
		t.Fatal(err)
	}
	if err := store.Wait(ctx, production, digestA); err != nil {
		t.Fatal(err)
	}
	if environment, ok, _ := store.Waiting(ctx, digestA); !ok || environment != production {
		t.Fatal("got the release not waiting")
	}
}
