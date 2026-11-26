package sources

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const archiveBody = "fake zstd archive bytes"

func archiveDigest() string { return digestOfBytes([]byte(archiveBody)) }

const codeTooLarge = chain.CodeBodyTooLarge

func trusted(t *testing.T) (testKey, *policyStore) {
	t.Helper()
	key := newKey(t, keyLaptop)
	return key, policyWith(t, map[string][]string{keyLaptop: {"strict"}}, map[string]testKey{keyLaptop: key})
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names = append(names, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// @obligation AC-17
// TestSignedUploadIdempotent proves a source signed by a policy key and named by its release answers 201 and stores
// the archive with its bundle, and the same upload again answers 200 and changes nothing.
func TestSignedUploadIdempotent(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	header := signedRelease(t, key, archiveDigest(), int64(len(archiveBody)))
	first := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody))
	if first.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want 201", first.Code, first.Body)
	}
	before := dirEntries(t, s.dir)
	hexName := strings.TrimPrefix(archiveDigest(), "sha256:")
	want := []string{
		filepath.Join(s.dir, "sources", hexName+".sigstore.json"), filepath.Join(s.dir, "sources", hexName+".tar.zst"),
	}
	if strings.Join(before, ",") != strings.Join(want, ",") {
		t.Fatalf("got files %v, want %v", before, want)
	}
	stored, err := os.ReadFile(want[1])
	if err != nil || string(stored) != archiveBody {
		t.Fatalf("got stored archive %q, %v", stored, err)
	}
	second := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody))
	if second.Code != http.StatusOK {
		t.Fatalf("got %d %s, want 200", second.Code, second.Body)
	}
	if after := dirEntries(t, s.dir); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("got files %v after the second upload, want %v", after, before)
	}
}

type refusalCase struct {
	name, path, header, media string
	length                    int64
	status                    int
	code                      string
	noPolicy                  bool
}

func refusalCases(t *testing.T, key testKey) []refusalCase {
	t.Helper()
	outsider := newKey(t, "outsider")
	other := digestOfBytes([]byte("another archive"))
	d, size := archiveDigest(), int64(len(archiveBody))
	ok := signedRelease(t, key, d, size)
	policyDoc := headerOf(t, key, "application/vnd.baori.trust-policy.v1+json", map[string]any{})
	noBuild := headerOf(t, key, "application/vnd.baori.release.v1+json", map[string]any{"x": 1})
	notObject := headerOf(t, key, "application/vnd.baori.release.v1+json", []int{1})
	tooBig := chain.SourceMaxBody + 1
	row := func(name, path, header string, status int, code string) refusalCase {
		return refusalCase{name: name, path: path, header: header, media: mediaType, status: status, code: code}
	}
	big := row("over 2 GiB by length", d, ok, 413, codeTooLarge)
	big.length = tooBig
	short := row("length over the release size", d, ok, 413, codeTooLarge)
	short.length = 1000
	nobody := row("no policy yet", d, ok, 403, codeNotTrusted)
	nobody.noPolicy = true
	gzip := row("wrong media type", d, ok, 400, codeWrongMedia)
	gzip.media = "application/gzip"
	bare := row("no media type", d, ok, 400, codeWrongMedia)
	bare.media = ""
	return []refusalCase{
		row("unsigned bundle", d, "bm90LWEtYnVuZGxl", 400, codeBadBundle),
		row("no bundle header", d, "", 400, codeBadBundle),
		row("header not base64url", d, "***", 400, codeBadBundle),
		row("digest differs from the path", other, ok, 400, codeDigestMismatch),
		row("path digest in uppercase", strings.ToUpper(d), ok, 400, codeDigestMismatch),
		row("path digest with dots", "sha256:../../etc/passwd", ok, 400, codeDigestMismatch),
		big,
		row("release size over 2 GiB", d, signedRelease(t, key, d, tooBig), 413, codeTooLarge),
		short,
		row("signer outside the policy", d, signedRelease(t, outsider, d, 10), 403, codeNotTrusted),
		nobody,
		gzip,
		bare,
		row("wrong payload type", d, policyDoc, 400, codeBadBundle),
		row("release without source build", d, noBuild, 400, codeBadBundle),
		row("release not a release", d, notObject, 400, codeBadBundle),
	}
}

// @obligation AC-18
// TestRefusedBeforeWriting proves an unsigned upload, one whose digest differs from the path, one over 2 GiB by
// Content-Length and one signed by a key outside the policy are each refused with their code before the body is read
// and nothing is written.
func TestRefusedBeforeWriting(t *testing.T) {
	key, policy := trusted(t)
	for _, c := range refusalCases(t, key) {
		t.Run(c.name, func(t *testing.T) {
			p := policy
			if c.noPolicy {
				p = &policyStore{}
			}
			s := newServer(t, p)
			length := c.length
			if length == 0 {
				length = 10
			}
			recorder := s.putBody(c.path, c.header, c.media, tripwire{t}, length)
			if recorder.Code != c.status || codeOf(t, recorder) != c.code {
				t.Fatalf("got %d %s, want %d %s", recorder.Code, recorder.Body, c.status, c.code)
			}
			if files := dirEntries(t, s.dir); len(files) != 0 {
				t.Errorf("got files %v, want nothing written", files)
			}
		})
	}
}

// TestTestScopeKeyAndTamperedBundle proves a key of the test scope is accepted for a source upload on a test
// environment, and a bundle whose payload changed after signing is bad-bundle.
func TestTestScopeKeyAndTamperedBundle(t *testing.T) {
	key := newKey(t, keyTester)
	policy := policyWith(t, map[string][]string{keyTester: {chain.ScopeTest}}, map[string]testKey{keyTester: key})
	policy = withEnvironments(t, policy, map[string]string{envPreview: chain.ScopeTest})
	s := newServer(t, policy)
	s.handler.Environment = envPreview
	header := signedRelease(t, key, archiveDigest(), -1)
	withCharset := "application/zstd; charset=binary"
	if got := s.put(archiveDigest(), header, withCharset, strings.NewReader(archiveBody)); got.Code != 201 {
		t.Fatalf("got %d %s, want 201 for a test key", got.Code, got.Body)
	}
	changed := `{"source_build":{"digest":"` + archiveDigest() + `","size_bytes":1}}`
	tampered := swapPayload(t, signedRelease(t, key, archiveDigest(), -1), changed)
	other := newServer(t, policy)
	other.handler.Environment = envPreview
	got := other.putBody(archiveDigest(), tampered, mediaType, tripwire{t}, 5)
	if got.Code != 400 || codeOf(t, got) != codeBadBundle {
		t.Errorf("got %d %s, want 400 bad-bundle", got.Code, got.Body)
	}
}

// TestBodyThatIsNotTheNamedArchiveLeavesNothing proves a body whose digest differs from the path is refused after
// streaming, and an oversize stream is body-too-large, each leaving no file.
func TestBodyThatIsNotTheNamedArchiveLeavesNothing(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	header := signedRelease(t, key, archiveDigest(), -1)
	wrong := s.put(archiveDigest(), header, mediaType, strings.NewReader("different bytes"))
	if wrong.Code != 400 || codeOf(t, wrong) != codeDigestMismatch {
		t.Fatalf("got %d %s, want 400 digest-mismatch", wrong.Code, wrong.Body)
	}
	s.store.MaxBytes = 4
	big := s.putBody(archiveDigest(), header, mediaType, strings.NewReader(archiveBody), -1)
	if big.Code != 413 || codeOf(t, big) != codeTooLarge {
		t.Fatalf("got %d %s, want 413 body-too-large", big.Code, big.Body)
	}
	if files := dirEntries(t, s.dir); len(files) != 0 {
		t.Errorf("got files %v, want nothing kept", files)
	}
}

// @obligation AC-49
// TestInterruptedLeavesNothing proves an upload cut off halfway leaves nothing in sources/ or its temp folder, and
// the same upload resent whole answers 201.
func TestInterruptedLeavesNothing(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	header := signedRelease(t, key, archiveDigest(), int64(len(archiveBody)))
	cut := io.MultiReader(strings.NewReader(archiveBody[:10]), iotest.ErrReader(io.ErrUnexpectedEOF))
	got := s.putBody(archiveDigest(), header, mediaType, cut, int64(len(archiveBody)))
	if got.Code != 400 || codeOf(t, got) != codeDigestMismatch {
		t.Fatalf("got %d %s, want 400 digest-mismatch for a cut off upload", got.Code, got.Body)
	}
	if files := dirEntries(t, s.dir); len(files) != 0 {
		t.Fatalf("got files %v after the cut upload, want none", files)
	}
	whole := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody))
	if whole.Code != http.StatusCreated {
		t.Errorf("got %d %s for the resent upload, want 201", whole.Code, whole.Body)
	}
}

// TestCancelledUploadLeavesNothing proves a request cancelled mid-body writes nothing and answers nothing.
func TestCancelledUploadLeavesNothing(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	header := signedRelease(t, key, archiveDigest(), -1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequestWithContext(ctx, http.MethodPut, "/", strings.NewReader(archiveBody))
	request.SetPathValue("source_digest", archiveDigest())
	request.Header.Set(BundleHeader, header)
	request.Header.Set("Content-Type", mediaType)
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	if recorder.Body.Len() != 0 || len(dirEntries(t, s.dir)) != 0 {
		t.Errorf("got body %q and files %v, want nothing", recorder.Body, dirEntries(t, s.dir))
	}
}

type failing struct {
	chain.SourceStore
	err error
}

func (f failing) Has(string) bool { return false }
func (f failing) Put(context.Context, string, []byte, io.Reader) error {
	return f.err
}

// TestStoreFailureAndPolicyFailureAnswerStateNotWritable proves a store that cannot write, a policy store that
// cannot read and a stored policy that does not parse each answer 500 state-not-writable, with a sentence.
func TestStoreFailureAndPolicyFailureAnswerStateNotWritable(t *testing.T) {
	key, policy := trusted(t)
	header := signedRelease(t, key, archiveDigest(), -1)
	broken := newServer(t, policy)
	broken.handler.Sources = failing{err: errors.New("disk full")}
	badPolicy := newServer(t, &policyStore{err: errors.New("unreadable")})
	garbled := newServer(t, &policyStore{found: true, current: chain.Signed{Payload: []byte("{")}})
	for name, s := range map[string]server{"store": broken, "policy read": badPolicy, "policy parse": garbled} {
		got := s.put(archiveDigest(), header, mediaType, strings.NewReader(archiveBody))
		if got.Code != 500 || codeOf(t, got) != "state-not-writable" {
			t.Errorf("%s: got %d %s, want 500 state-not-writable", name, got.Code, got.Body)
		}
	}
}

// TestDuplicateKeyIdInThePolicyIsRefusedNotTrusted proves a policy that lists one key id twice trusts nobody.
func TestDuplicateKeyIdInThePolicyIsRefusedNotTrusted(t *testing.T) {
	key, policy := trusted(t)
	doubled := bytes.Replace(policy.current.Payload, []byte(`"keys":[`), []byte(`"keys":[`+string(keyJSON(key))+`,`), 1)
	policy.current.Payload = doubled
	s := newServer(t, policy)
	got := s.put(archiveDigest(), signedRelease(t, key, archiveDigest(), -1), mediaType, strings.NewReader(archiveBody))
	if got.Code != 500 || codeOf(t, got) != "state-not-writable" {
		t.Errorf("got %d %s, want 500 state-not-writable", got.Code, got.Body)
	}
}

func keyJSON(key testKey) []byte {
	return []byte(`{"algorithm":"ecdsa-p256-sha256","key_id":"` + key.id + `","public_key":"` + key.public +
		`","scope":["strict"]}`)
}

// @obligation AC-48
// TestUploadLimits proves a seventh upload in a minute from one caller and a third upload while two are in flight
// each answer 429 too-many-uploads, before the body is read.
func TestUploadLimits(t *testing.T) {
	key, policy := trusted(t)
	s := newServer(t, policy)
	header := signedRelease(t, key, archiveDigest(), -1)
	at := &clock{now: time.Unix(1000, 0)}
	limiter := chain.NewLimiter(at)
	route := chain.SourceRoute()
	mounted := chain.Limit(route, limiter, chain.BodyLimit(route, s.handler))
	send := func(from string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/", strings.NewReader(archiveBody))
		request.SetPathValue("source_digest", archiveDigest())
		request.RemoteAddr = from + ":4000"
		request.Header.Set(BundleHeader, header)
		request.Header.Set("Content-Type", mediaType)
		recorder := httptest.NewRecorder()
		mounted.ServeHTTP(recorder, request)
		return recorder
	}
	for i := range chain.UploadsPerMinute {
		if got := send("10.0.0.1"); got.Code >= 400 {
			t.Fatalf("upload %d: got %d %s, want it taken", i+1, got.Code, got.Body)
		}
	}
	seventh := send("10.0.0.1")
	if seventh.Code != 429 || codeOf(t, seventh) != "too-many-uploads" {
		t.Fatalf("got %d %s, want 429 too-many-uploads", seventh.Code, seventh.Body)
	}
	first, _ := limiter.Take("10.0.0.2")
	second, _ := limiter.Take("10.0.0.3")
	third := send("10.0.0.4")
	if third.Code != 429 || codeOf(t, third) != "too-many-uploads" {
		t.Errorf("got %d %s, want 429 with two in flight", third.Code, third.Body)
	}
	first()
	second()
}

// swapPayload replaces the signed payload of a bundle header with another document and keeps the signature.
func swapPayload(t *testing.T, header, document string) string {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(header)
	if err != nil {
		t.Fatal(err)
	}
	var bundle map[string]any
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatal(err)
	}
	bundle["dsseEnvelope"].(map[string]any)["payload"] = base64.StdEncoding.EncodeToString([]byte(document))
	out, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(out)
}
