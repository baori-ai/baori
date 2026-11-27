package keyless

import (
	"errors"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/verify"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// opaque reports whether a payload type is a Baori document a keyless bundle may carry that is not an in-toto
// statement. sigstore-go runs every check on it, the log entry, the chain, the SCT and the envelope signature over the
// PAE bytes, and only skips reading the payload as an in-toto statement, which it would refuse after every check
// passed. The release and the desired state a --ci release sends beside it (gap 1c) are the types the server
// verifies keyless.
func opaque(want dsse.PayloadType) bool {
	return want == dsse.PayloadTypeRelease || want == dsse.PayloadTypeC9DesiredState
}

var errNoEnvelope = errors.New("the bundle carries no DSSE envelope")

// entityFor gives sigstore-go the bundle as it is, or, for an opaque payload type, the bundle with an envelope that
// reads no statement. Every other part, the raw envelope it verifies included, is the bundle's own.
func entityFor(b *bundle.Bundle, want dsse.PayloadType) verify.SignedEntity {
	if opaque(want) {
		return opaqueEntity{b}
	}
	return b
}

type opaqueEntity struct{ *bundle.Bundle }

func (e opaqueEntity) SignatureContent() (verify.SignatureContent, error) {
	content, err := e.Bundle.SignatureContent()
	if err != nil {
		return nil, err
	}
	env := content.EnvelopeContent()
	if env == nil {
		return nil, errNoEnvelope
	}
	return opaqueSignature{SignatureContent: content, env: noStatement(env, env.Statement)}, nil
}

type opaqueSignature struct {
	verify.SignatureContent
	env verify.EnvelopeContent
}

func (s opaqueSignature) EnvelopeContent() verify.EnvelopeContent { return s.env }

// opaqueEnvelope keeps the raw envelope sigstore-go verifies and gives an empty statement. S is the statement type of
// sigstore-go, taken from the envelope's own Statement method so this package imports nothing beyond sigstore-go.
type opaqueEnvelope[S any] struct{ verify.EnvelopeContent }

func (opaqueEnvelope[S]) Statement() (S, error) {
	var none S
	return none, nil
}

func noStatement[S any](env verify.EnvelopeContent, _ func() (S, error)) opaqueEnvelope[S] {
	return opaqueEnvelope[S]{env}
}
