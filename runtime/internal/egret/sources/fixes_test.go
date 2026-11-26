package sources

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The key and environment names the tests share.
const (
	keyLaptop  = "laptop"
	keyTester  = "tester"
	envPreview = "preview"
)

// withEnvironments gives the policy the environments named, each with its rules.
func withEnvironments(t *testing.T, policy *policyStore, rules map[string]string) *policyStore {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(policy.current.Payload, &document); err != nil {
		t.Fatal(err)
	}
	environments := map[string]any{}
	for name, rule := range rules {
		environments[name] = map[string]any{"rules": rule}
	}
	document["environments"] = environments
	payload, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return &policyStore{current: chain.Signed{Digest: chain.DigestOf(payload), Payload: payload}, found: true}
}

// TestTestScopeKeyOnlyOnATestEnvironment proves a source signed by a key of test scope is taken only by a server
// whose environment the policy marks test, and refused with signer-not-trusted on production, on a strict
// environment and on a server that names no environment; a strict key is taken on each.
//
// @obligation AC-18
func TestTestScopeKeyOnlyOnATestEnvironment(t *testing.T) {
	tester, strict := newKey(t, keyTester), newKey(t, keyLaptop)
	base := policyWith(t, map[string][]string{keyTester: {chain.ScopeTest}, keyLaptop: {"strict"}},
		map[string]testKey{keyTester: tester, keyLaptop: strict})
	rules := map[string]string{envPreview: chain.ScopeTest, production: chain.ScopeStrict, "qa": chain.ScopeStrict}
	policy := withEnvironments(t, base, rules)
	for environment, want := range map[string]int{envPreview: 201, "production": 403, "qa": 403, "": 403} {
		for key, code := range map[*testKey]int{&tester: want, &strict: 201} {
			s := newServer(t, policy)
			s.handler.Environment = environment
			header := signedRelease(t, *key, archiveDigest(), -1)
			got := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody))
			if got.Code != code {
				t.Errorf("environment %q: got %d %s, want %d", environment, got.Code, got.Body, code)
			}
			if code == 403 && (codeOf(t, got) != codeNotTrusted || s.store.Has(archiveDigest())) {
				t.Errorf("environment %q: a refused source was stored or answered %s", environment, got.Body)
			}
		}
	}
}

// TestChunkedBodyPastTheDeclaredSizeIsRefused proves a body with no Content-Length that runs past the size the
// release declares is refused with body-too-large once it passes it, and leaves nothing.
//
// @obligation AC-48
func TestChunkedBodyPastTheDeclaredSizeIsRefused(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	header := signedRelease(t, key, archiveDigest(), int64(len(archiveBody)))
	read := 0
	endless := reader{read: func(p []byte) (int, error) {
		read += len(p)
		if read > 1<<20 {
			t.Fatal("the server read far past the declared size")
		}
		return copy(p, strings.Repeat("x", len(p))), nil
	}}
	got := s.putBody(archiveDigest(), header, mediaType, endless, -1)
	if got.Code != 413 || codeOf(t, got) != codeTooLarge {
		t.Fatalf("got %d %s, want 413 body-too-large", got.Code, got.Body)
	}
	if files := dirEntries(t, s.dir); len(files) != 0 {
		t.Errorf("left %v", files)
	}
}

// TestOneSignerIsLimitedAfterVerification proves a signer that sends a seventh source in a minute is refused with
// too-many-uploads whatever address it comes from, and only once its bundle verified: an unsigned flood from the same
// addresses counts nothing against it.
//
// @obligation AC-48
func TestOneSignerIsLimitedAfterVerification(t *testing.T) {
	key, policy := trusted(t)
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(policy, store, "", &clock{now: time.Unix(1000, 0)})
	s := server{handler: handler, store: store, dir: dir}
	for range 10 {
		if got := s.put(archiveDigest(), "bm90IGEgYnVuZGxl", mediaType, strings.NewReader(archiveBody)); got.Code != 400 {
			t.Fatalf("an unsigned upload got %d", got.Code)
		}
	}
	header := signedRelease(t, key, archiveDigest(), -1)
	for i := range chain.UploadsPerMinute {
		if got := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody)); got.Code >= 400 {
			t.Fatalf("upload %d: got %d %s", i+1, got.Code, got.Body)
		}
	}
	seventh := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody))
	if seventh.Code != 429 || codeOf(t, seventh) != chain.CodeTooManyUploads {
		t.Fatalf("got %d %s, want 429 too-many-uploads", seventh.Code, seventh.Body)
	}
}

// TestUploadRefusedWhenTheStateVolumeIsShort proves an upload that would leave the state volume under its floor,
// with the uploads already under way counted, is refused with state-not-writable before the body is read.
//
// @obligation AC-48
func TestUploadRefusedWhenTheStateVolumeIsShort(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	s.store.free = func(string) (uint64, error) { return uint64(DefaultFloor) + 100, nil }
	header := signedRelease(t, key, archiveDigest(), 60)
	end, err := s.store.Reserve(50)
	if err != nil {
		t.Fatalf("the first reservation: %v", err)
	}
	got := s.putBody(archiveDigest(), header, mediaType, tripwire{t}, 60)
	if got.Code != 500 || codeOf(t, got) != chain.CodeStateNotWritable {
		t.Fatalf("got %d %s, want 500 state-not-writable", got.Code, got.Body)
	}
	end()
	s.store.free = func(string) (uint64, error) { return 0, errors.New("statfs") }
	if got := s.putBody(archiveDigest(), header, mediaType, tripwire{t}, 60); got.Code != 500 {
		t.Fatalf("an unreadable free space got %d, want 500", got.Code)
	}
}

// TestLargestBundleReachesTheHandler proves a public server with MaxHeaderBytes takes the header of the largest
// bundle the CLI writes, so the handler, not net/http, answers it.
//
// @obligation AC-48
func TestLargestBundleReachesTheHandler(t *testing.T) {
	_, policy := trusted(t)
	s := newServer(t, policy)
	mux := http.NewServeMux()
	mux.Handle(chain.SourcePattern, s.handler)
	front := httptest.NewUnstartedServer(mux)
	front.Config.MaxHeaderBytes = MaxHeaderBytes
	front.Start()
	defer front.Close()
	header := base64.RawURLEncoding.EncodeToString(make([]byte, MaxBundle))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
		front.URL+"/_baori/v1/sources/"+archiveDigest(), strings.NewReader(archiveBody))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set(BundleHeader, header)
	request.Header.Set("Content-Type", mediaType)
	answer, err := front.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != 400 {
		t.Fatalf("a %d byte bundle got %d, want the handler's 400 bad-bundle", MaxBundle, answer.StatusCode)
	}
}

// TestSlowBodyIsCutOff proves a body that stops sending is cut off after the idle time, answers no 201 and leaves
// nothing in the store.
//
// @obligation AC-49
func TestSlowBodyIsCutOff(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	s.handler.Idle = 100 * time.Millisecond
	front := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("source_digest", archiveDigest())
		s.handler.ServeHTTP(w, r)
	}))
	front.Start()
	defer front.Close()
	pipeIn, pipeOut := io.Pipe()
	defer func() { _ = pipeOut.Close() }()
	go func() { _, _ = pipeOut.Write([]byte("fake")) }()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, front.URL+"/", pipeIn)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set(BundleHeader, signedRelease(t, key, archiveDigest(), -1))
	request.Header.Set("Content-Type", mediaType)
	done := make(chan int, 1)
	go func() {
		answer, err := front.Client().Do(request)
		if err != nil {
			done <- 0
			return
		}
		_ = answer.Body.Close()
		done <- answer.StatusCode
	}()
	select {
	case code := <-done:
		if code == 201 {
			t.Fatal("a stalled body was stored")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a stalled body held the upload past its idle time")
	}
	if files := dirEntries(t, s.dir); len(files) != 0 {
		t.Errorf("left %v", files)
	}
}

// TestOrphanBundleSweptAtStart proves a release bundle whose archive never arrived, as a stop between the two
// renames leaves it, is removed when the store opens, and a bundle with its archive stays.
//
// @obligation AC-49
func TestOrphanBundleSweptAtStart(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), archiveDigest(), []byte("{}"), strings.NewReader(archiveBody)); err != nil {
		t.Fatal(err)
	}
	orphan := store.bundle(strings.Repeat("ab", 32))
	if err := os.WriteFile(orphan, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the orphan bundle stayed: %v", err)
	}
	if _, err := os.Stat(store.bundle(strings.TrimPrefix(archiveDigest(), "sha256:"))); err != nil {
		t.Errorf("the kept bundle went: %v", err)
	}
}

// TestConcurrentWritesOfOneDigestKeepBoth proves many uploads of one archive at once leave the archive with its
// bundle.
//
// @obligation AC-73
func TestConcurrentWritesOfOneDigestKeepBoth(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 16)
	for range 16 {
		go func() {
			errs <- store.Put(context.Background(), archiveDigest(), []byte("{}"), strings.NewReader(archiveBody))
		}()
	}
	for range 16 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	hexDigest := strings.TrimPrefix(archiveDigest(), "sha256:")
	for _, path := range []string{store.archive(hexDigest), store.bundle(hexDigest)} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s is missing: %v", path, err)
		}
	}
}

// TestRetentionKeepsTheServingRelease proves the release an environment runs now keeps its build and source when
// newer approved releases push it out of rollback_keep, and a source a release awaiting approval names stays.
//
// @obligation AC-19
func TestRetentionKeepsTheServingRelease(t *testing.T) {
	serving := rel(1, production, true)
	serving.Serving = true
	releases := []Release{serving}
	ages := map[string]time.Duration{srcDigest(1): time.Hour, srcDigest(9): time.Hour}
	for n := 2; n <= 6; n++ {
		releases = append(releases, rel(n, production, true))
		ages[srcDigest(n)] = time.Hour
	}
	aged := rel(7, production, true)
	aged.Sequence = 0
	aged.SourceDigest = srcDigest(9)
	pending := rel(8, production, false)
	pending.SourceDigest, pending.AwaitingApproval = srcDigest(9), true
	releases = append(releases, aged, pending)
	store := stock(t, ages)
	removed := &builds{}
	if _, err := sweeper(store, removed, releases, 5).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(removed.removed, relDigest(1)) || slices.Contains(removed.removed, relDigest(8)) {
		t.Errorf("removed %v, which holds the serving or the pending release", removed.removed)
	}
	if !slices.Contains(removed.removed, relDigest(7)) {
		t.Errorf("removed %v, want the aged out release 7", removed.removed)
	}
	if got := digestsOf(t, store); !slices.Contains(got, srcDigest(1)) || !slices.Contains(got, srcDigest(9)) {
		t.Errorf("got sources %v, want the serving and the pending ones kept", got)
	}
}

// TestRetentionKeepsAllOfStagingAndDropsOldTestBuilds proves every staging release is kept however many there are,
// and the builds of a test environment's releases outside its newest ten are removed.
//
// @obligation AC-19
func TestRetentionKeepsAllOfStagingAndDropsOldTestBuilds(t *testing.T) {
	var releases []Release
	for n := 1; n <= 12; n++ {
		releases = append(releases, rel(n, EnvStaging, false), rel(100+n, envPreview, false))
	}
	removed := &builds{}
	if _, err := sweeper(stock(t, nil), removed, releases, 5).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	slices.Sort(removed.removed)
	want := []string{relDigest(101), relDigest(102)}
	slices.Sort(want)
	if !slices.Equal(removed.removed, want) {
		t.Errorf("removed %v, want the two oldest preview builds alone", removed.removed)
	}
}

// TestHeaderCapFitsTheLargestBundle proves the route's header cap is the encoded length of the largest bundle and
// fits under the public server's MaxHeaderBytes with room for the other headers.
//
// @obligation AC-48
func TestHeaderCapFitsTheLargestBundle(t *testing.T) {
	if maxBundleB64 != dsse.HeaderLimit(MaxBundle) || maxBundleB64+64<<10 > MaxHeaderBytes {
		t.Fatalf("header cap %d for a %d byte bundle under MaxHeaderBytes %d", maxBundleB64, MaxBundle, MaxHeaderBytes)
	}
}
