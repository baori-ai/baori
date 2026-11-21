// Package conformance is the Go runner of the connector-protocol conformance kit in packages/contract/conformance. It
// gives every kit case the same verdict as the TS runner of @baori/contract, so Egret's simulator and the real
// connector read one source: the signature under the pinned keys alone, the closed desired-state schema with its
// closed list of actions, the time window, and that a document is newer than the last applied.
package conformance

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The verdicts and the refusal classes a runner gives, the classes the observed state counts.
const (
	Accept        = "accept"
	Refuse        = "refuse"
	CodeDocument  = "document"
	CodeSignature = "signature"
	CodeAction    = "action"
	CodeReplay    = "replay"
)

// ErrKit is returned for a kit that cannot be read or whose keys or schema cannot be used.
var ErrKit = errors.New("conformance: the kit cannot be read")

// Case is one fixture: a signed document, held as its three dot-separated parts so no line of the kit reads as a
// token, and the verdict every runner must give.
type Case struct {
	Name    string   `json:"name"`
	Parts   []string `json:"token_parts"`
	Verdict string   `json:"verdict"`
	Code    string   `json:"code,omitempty"`
}

// Token is the compact JWS the case holds, its parts joined by dots.
func (c Case) Token() string {
	return strings.Join(c.Parts, ".")
}

// Kit is the conformance kit as kit.json holds it.
type Kit struct {
	ContractVersion string          `json:"contract_version"`
	Schema          string          `json:"schema"`
	Keys            json.RawMessage `json:"keys"`
	Now             int64           `json:"now"`
	LastIssuedAt    int64           `json:"last_iat"`
	Cases           []Case          `json:"cases"`
}

// Verdict is what a runner says of one document: accept, or refuse with a class.
type Verdict struct {
	Verdict string `json:"verdict"`
	Code    string `json:"code,omitempty"`
}

// Runner checks documents against one kit's pinned keys, clock and last applied document.
type Runner struct {
	keys  map[string]signing.JWK
	shape *schema.Schema
	now   time.Time
	last  egret.Seq
}

// NewRunner reads a kit and the desired-state schema it names.
func NewRunner(kitJSON, desiredSchema []byte) (*Runner, Kit, error) {
	var kit Kit
	if err := json.Unmarshal(kitJSON, &kit); err != nil {
		return nil, Kit{}, ErrKit
	}
	keys, err := signing.ParseKeys(kit.Keys)
	if err != nil || len(keys) == 0 {
		return nil, Kit{}, ErrKit
	}
	shape, err := schema.CompileWithFormats("", desiredSchema)
	if err != nil {
		return nil, Kit{}, ErrKit
	}
	runner := &Runner{
		keys: keys, shape: shape, now: time.Unix(kit.Now, 0),
		last: egret.SeqAt(time.Unix(kit.LastIssuedAt, 0)),
	}
	return runner, kit, nil
}

type window struct {
	Expires   *int64 `json:"exp"`
	NotBefore *int64 `json:"nbf"`
	IssuedAt  int64  `json:"iat"`
}

func refuse(code string) Verdict {
	return Verdict{Verdict: Refuse, Code: code}
}

func (r *Runner) lookup(kid string) (signing.JWK, error) {
	key, ok := r.keys[kid]
	if !ok {
		return signing.JWK{}, ErrKit
	}
	return key, nil
}

// Check gives the verdict of one compact JWS document.
func (r *Runner) Check(token string) Verdict {
	payload, _, err := signing.VerifyJWT(token, r.lookup)
	if err != nil {
		return refuse(CodeSignature)
	}
	var decoded any
	if json.Unmarshal(payload, &decoded) != nil {
		return refuse(CodeDocument)
	}
	if problems := r.shape.Validate(decoded); len(problems) > 0 {
		return refuse(shapeCode(problems))
	}
	var times window
	if json.Unmarshal(payload, &times) != nil {
		return refuse(CodeDocument)
	}
	return r.timeVerdict(times)
}

func shapeCode(problems []schema.Problem) string {
	for _, p := range problems {
		if strings.HasPrefix(p.Pointer, "/actions") {
			return CodeAction
		}
	}
	return CodeDocument
}

func (r *Runner) timeVerdict(times window) Verdict {
	now := r.now.Unix()
	if (times.Expires != nil && now > *times.Expires) || (times.NotBefore != nil && now < *times.NotBefore) {
		return refuse(CodeDocument)
	}
	seq := egret.SeqAt(time.Unix(times.IssuedAt, 0))
	if seq == r.last {
		return refuse(CodeReplay)
	}
	if !seq.Newer(r.last) {
		return refuse(CodeDocument)
	}
	return Verdict{Verdict: Accept}
}
