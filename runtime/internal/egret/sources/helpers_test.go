package sources

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// clock is a settable clock; Sleep moves it forward at once.
type clock struct {
	mu  sync.Mutex
	now time.Time
	end error
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.end != nil {
		return c.end
	}
	c.now = c.now.Add(d)
	return nil
}

type testKey struct {
	id     string
	signer dsse.Signer
	public string
}

func newKey(t *testing.T, name string) testKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(name))
	id := "sha256:" + hex.EncodeToString(sum[:])
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, private)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{id: id, signer: signer, public: base64.StdEncoding.EncodeToString(der)}
}

// policyOf is a stored trust policy listing the keys, each with its scope.
type policyStore struct {
	current chain.Signed
	found   bool
	err     error
}

func (p *policyStore) Current() (chain.Signed, bool, error) { return p.current, p.found, p.err }

func (p *policyStore) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (p *policyStore) Append(chain.Signed) error                   { return nil }
func (p *policyStore) History() ([]chain.Signed, error)            { return nil, nil }

func policyWith(t *testing.T, scoped map[string][]string, keys map[string]testKey) *policyStore {
	t.Helper()
	var list []map[string]any
	for name, key := range keys {
		list = append(list, map[string]any{
			"algorithm": "ecdsa-p256-sha256", "key_id": key.id, "public_key": key.public, "scope": scoped[name],
		})
	}
	payload, err := json.Marshal(map[string]any{"keys": list})
	if err != nil {
		t.Fatal(err)
	}
	return &policyStore{current: chain.Signed{Digest: chain.DigestOf(payload), Payload: payload}, found: true}
}

func digestOfBytes(raw []byte) string { return chain.DigestOf(raw) }

// signedRelease is the base64url header of a release bundle naming the source digest and size, signed by key.
func signedRelease(t *testing.T, key testKey, source string, size int64) string {
	t.Helper()
	build := map[string]any{"digest": source}
	if size >= 0 {
		build["size_bytes"] = size
	}
	return headerOf(t, key, string(dsse.PayloadTypeRelease), map[string]any{"source_build": build})
}

func headerOf(t *testing.T, key testKey, payloadType string, document any) string {
	t.Helper()
	payload, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := key.signer.Sign(dsse.PayloadType(payloadType), payload)
	if err != nil {
		t.Fatal(err)
	}
	var env dsse.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	bundle, err := json.Marshal(map[string]any{
		"mediaType": dsse.BundleMediaType, "verificationMaterial": map[string]any{"publicKey": map[string]any{"hint": "k"}},
		"dsseEnvelope": env,
	})
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(bundle)
}

// tripwire is a body that fails the test when anything reads it.
type tripwire struct{ t *testing.T }

func (b tripwire) Read([]byte) (int, error) {
	b.t.Helper()
	b.t.Error("the server read the body before it finished its checks")
	return 0, errors.New("read")
}

type server struct {
	handler Handler
	store   *Store
	dir     string
}

func newServer(t *testing.T, policy *policyStore) server {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return server{handler: Handler{Policies: policy, Sources: store}, store: store, dir: dir}
}

func (s server) put(digest, header, contentType string, body *strings.Reader) *httptest.ResponseRecorder {
	return s.putBody(digest, header, contentType, body, int64(body.Len()))
}

func (s server) putBody(digest, header, contentType string, body bodyReader, length int64) *httptest.ResponseRecorder {
	target := "/_baori/v1/sources/" + digest
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPut, target, readerOf(body))
	request.SetPathValue("source_digest", digest)
	request.ContentLength = length
	if header != "" {
		request.Header.Set(BundleHeader, header)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	recorder := httptest.NewRecorder()
	chain.BodyLimit(chain.SourceRoute(), s.handler).ServeHTTP(recorder, request)
	return recorder
}

type bodyReader interface{ Read([]byte) (int, error) }

type reader struct{ read func([]byte) (int, error) }

func (r reader) Read(p []byte) (int, error) { return r.read(p) }
func (r reader) Close() error               { return nil }

func readerOf(body bodyReader) reader { return reader{read: body.Read} }

func codeOf(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code     string `json:"code"`
		Sentence string `json:"sentence"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("got body %q, want a refusal JSON body", recorder.Body.String())
	}
	if body.Sentence == "" {
		t.Errorf("refusal %s has no sentence", body.Code)
	}
	return body.Code
}
