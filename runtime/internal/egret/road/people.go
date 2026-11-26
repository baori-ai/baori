package road

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// PeopleOptions is what the people route needs: the policy store whose digest each reply names, the policy signers,
// the people store, the clock and the per-caller limiter.
type PeopleOptions struct {
	Policies chain.PolicyStore
	Signers  seams.PolicySigners
	People   seams.PeopleStore
	Now      seams.Now
	Limiter  *chain.Limiter
}

type peopleHandler struct {
	base
	o PeopleOptions
}

// NewPeopleHandler is the people route (FR-26), behind its limiter and 64 KiB body limit. Mount it on
// chain.PeoplePattern.
func NewPeopleHandler(o PeopleOptions) http.Handler {
	h := peopleHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.PeopleRoute(), o.Limiter, o.Now, h)
}

// ServeHTTP checks, in this order: the path digest, the media type, the bundle and its payload type (bad-bundle), the
// payload bytes against the path digest, the signature under a key of the current policy (signer-not-trusted), the
// people-document shape (bad-bundle), and that it names this policy's project and one of its environments
// (people-not-in-policy). Then it stores the document once by digest: 201 the first time, 200 for the same bundle
// again, and digest-mismatch for another bundle of the same digest.
func (h peopleHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.PeopleRoute()
	digest, ok := route.Digest(r)
	if !ok {
		h.refuse(w, route, chain.CodeDigestMismatch)
		return
	}
	if !mediaIs(r.Header.Get("Content-Type"), bundleType) {
		h.refuse(w, route, chain.CodeWrongMediaType)
		return
	}
	doc, code := h.document(r, digest)
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	_, err := h.o.People.Get(r.Context(), digest)
	stored := err == nil
	if err := h.o.People.Put(r.Context(), doc); err != nil {
		code := chain.CodeStateNotWritable
		if errors.Is(err, seams.ErrExists) {
			code = chain.CodeDigestMismatch
		}
		h.refuse(w, route, code)
		return
	}
	status := http.StatusCreated
	if stored {
		status = http.StatusOK
	}
	h.answer(w, status, map[string]any{"digest": digest, keyEnvironment: doc.Environment})
}

// document reads and verifies the bundle into the document the store keeps, or gives the refusal code.
func (h peopleHandler) document(r *http.Request, digest string) (seams.PeopleDocument, string) {
	bundle, code := readBody(r)
	if code != "" {
		return seams.PeopleDocument{}, code
	}
	payload, ok := signedPayload(bundle, dsse.PayloadTypePeopleDocument)
	if !ok {
		return seams.PeopleDocument{}, chain.CodeBadBundle
	}
	if chain.DigestOf(payload) != digest {
		return seams.PeopleDocument{}, chain.CodeDigestMismatch
	}
	signed, err := h.o.Signers(r.Context(), bundle, dsse.PayloadTypePeopleDocument)
	if err != nil {
		return seams.PeopleDocument{}, signerCode(err, chain.CodeSignerNotTrusted)
	}
	var doc contract.PeopleDocument
	if !shaped("people-document", "", payload) || !strict(payload, &doc) {
		return seams.PeopleDocument{}, chain.CodeBadBundle
	}
	if _, ok := signed.Policy.Environments[doc.Environment]; !ok || string(doc.Project) != string(signed.Policy.Project) {
		return seams.PeopleDocument{}, chain.CodePeopleNotInPolicy
	}
	return seams.PeopleDocument{
		Digest: digest, Project: string(doc.Project), Environment: doc.Environment, People: doc.People,
		Payload: payload, Bundle: bundle,
	}, ""
}

// peopleFolder is the folder under the connector folder people documents are kept in, one file per digest.
const peopleFolder = "people"

// hexDigest is a people document digest a file may be named by.
var hexDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// PeopleFiles is the seams.PeopleStore of the connector: each people document in <Dir>/people/<hex>.json, mode 0600,
// written once by digest. Only the policy-feed writer and the viewing link read it.
type PeopleFiles struct {
	Dir string
}

// peopleFile is one kept document.
type peopleFile struct {
	Project     string   `json:"project"`
	Environment string   `json:"environment"`
	People      []string `json:"people"`
	Payload     []byte   `json:"payload"`
	Bundle      []byte   `json:"bundle"`
}

// Put keeps a document by its digest, once: the same payload and bundle again is nil, other bytes seams.ErrExists. It
// writes a temporary file and links it into place, so two writers never both win and a reader never sees half.
func (p PeopleFiles) Put(ctx context.Context, doc seams.PeopleDocument) error {
	path, err := p.path(doc.Digest)
	if err != nil {
		return err
	}
	if _, err := p.Get(ctx, doc.Digest); err == nil {
		return p.same(ctx, doc)
	}
	raw, err := json.Marshal(peopleFile{
		Project: doc.Project, Environment: doc.Environment, People: doc.People, Payload: doc.Payload, Bundle: doc.Bundle,
	})
	if err != nil {
		return fmt.Errorf("writing a people document: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil { //nolint:gosec // a digest-named path, checked
		return fmt.Errorf("making the people folder: %w", err)
	}
	if err := linkOnce(path, raw); !errors.Is(err, seams.ErrExists) {
		return err
	}
	return p.same(ctx, doc)
}

// same is nil when the document held under the digest has exactly these bytes, seams.ErrExists otherwise.
func (p PeopleFiles) same(ctx context.Context, doc seams.PeopleDocument) error {
	held, err := p.Get(ctx, doc.Digest)
	if err == nil && bytes.Equal(held.Payload, doc.Payload) && bytes.Equal(held.Bundle, doc.Bundle) {
		return nil
	}
	return seams.ErrExists
}

// linkOnce writes raw to a temporary file and hard-links it to path, failing with seams.ErrExists when path exists.
func linkOnce(path string, raw []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".people-*")
	if err != nil {
		return fmt.Errorf("writing a people document: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }() //nolint:gosec // the temporary file this function made
	_, writeErr := temp.Write(raw)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return fmt.Errorf("writing a people document: %w", err)
	}
	if err := os.Link(temp.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return seams.ErrExists
		}
		return fmt.Errorf("storing a people document: %w", err)
	}
	return nil
}

// Get gives the document kept under a digest, or seams.ErrNotFound.
func (p PeopleFiles) Get(_ context.Context, digest string) (seams.PeopleDocument, error) {
	path, err := p.path(digest)
	if err != nil {
		return seams.PeopleDocument{}, err
	}
	raw, err := os.ReadFile(path) //nolint:gosec // a digest-named file in the connector folder
	if errors.Is(err, os.ErrNotExist) {
		return seams.PeopleDocument{}, seams.ErrNotFound
	}
	if err != nil {
		return seams.PeopleDocument{}, fmt.Errorf("reading a people document: %w", err)
	}
	var file peopleFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return seams.PeopleDocument{}, fmt.Errorf("reading a people document: %w", err)
	}
	return seams.PeopleDocument{
		Digest: digest, Project: file.Project, Environment: file.Environment, People: file.People,
		Payload: file.Payload, Bundle: file.Bundle,
	}, nil
}

// path is the file of a digest; a digest that is not sha256 and 64 hex digits is never a file name.
func (p PeopleFiles) path(digest string) (string, error) {
	if !hexDigest.MatchString(digest) {
		return "", seams.ErrNotFound
	}
	return filepath.Join(p.Dir, peopleFolder, strings.TrimPrefix(digest, "sha256:")+".json"), nil
}
