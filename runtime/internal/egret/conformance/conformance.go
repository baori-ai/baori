// Package conformance is the Go runner of the C9 conformance kit in packages/contract/conformance/kit.json. It gives
// every kit case the same verdict, code and class as the TS runner of @baori/contract, so Egret's simulator and the
// real connector read one source. The checks run in this order: the DSSE envelope under the pinned keys and the kit's
// payload type through dsse.Verifier (a signature failure gives the dsse code, class signature), the closed
// desired-state schema with its closed list of actions (document-shape, or action-off-list), the window with 60
// seconds of skew and a one hour lifetime (document-window), a nonce already seen (document-replay, class replay), and
// a sequence not above the last applied (document-older).
package conformance

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// The verdicts, and the refusal classes the observed state counts.
const (
	Accept         = "accept"
	Refuse         = "refuse"
	ClassDocument  = "document"
	ClassSignature = "signature"
	ClassAction    = "action"
	ClassReplay    = "replay"
)

// CodeActionOffList is the code of a desired state naming an action off the closed list.
const CodeActionOffList = "action-off-list"

// ErrKit is returned for a kit that cannot be read or whose keys or schema cannot be used.
var ErrKit = errors.New("conformance: the kit cannot be read; check kit.json, its keys and the schemas it names")

// Case is one fixture: the exact input, a DSSE envelope as text or a compact JWS held as its parts so no line of the
// kit reads as a token, and the verdict, code and class every runner must give.
type Case struct {
	Name    string   `json:"name"`
	Input   string   `json:"input,omitempty"`
	Parts   []string `json:"input_parts,omitempty"`
	Verdict string   `json:"verdict"`
	Code    string   `json:"code,omitempty"`
	Class   string   `json:"class,omitempty"`
}

// Raw is the exact input of the case: its envelope text, or its parts joined by dots.
func (c Case) Raw() string {
	if c.Input != "" {
		return c.Input
	}
	return strings.Join(c.Parts, ".")
}

// Key is one pinned key of the kit, a keyEntry of common.json with its declared scheme.
type Key struct {
	KeyID     string `json:"keyid"`
	Scheme    string `json:"scheme"`
	PublicKey string `json:"public_key"`
}

// Kit is the C9 conformance kit as kit.json holds it.
type Kit struct {
	ContractVersion string   `json:"contract_version"`
	Schema          string   `json:"schema"`
	PayloadType     string   `json:"payload_type"`
	Keys            []Key    `json:"keys"`
	Now             string   `json:"now"`
	LastSequence    int64    `json:"last_sequence"`
	SeenNonces      []string `json:"seen_nonces"`
	Cases           []Case   `json:"cases"`
}

// Verdict is what a runner says of one document: accept, or refuse with a code and a class.
type Verdict struct {
	Verdict string `json:"verdict"`
	Code    string `json:"code,omitempty"`
	Class   string `json:"class,omitempty"`
}

// Runner checks documents against one kit's pinned keys, clock, last sequence and seen nonces.
type Runner struct {
	verifier dsse.Verifier
	pt       dsse.PayloadType
	shape    *schema.Schema
	now      time.Time
	last     int64
	seen     []string
}

// NewRunner reads a kit and the schemas it needs: the desired-state schema and common.json it refers to.
func NewRunner(kitJSON, desiredSchema, commonSchema []byte) (*Runner, Kit, error) {
	var kit Kit
	if err := json.Unmarshal(kitJSON, &kit); err != nil || len(kit.Keys) == 0 || kit.PayloadType == "" {
		return nil, Kit{}, ErrKit
	}
	keys := make([]dsse.Key, 0, len(kit.Keys))
	for _, entry := range kit.Keys {
		key, err := dsse.KeyFromPEM(entry.KeyID, dsse.Scheme(entry.Scheme), []byte(entry.PublicKey))
		if err != nil {
			return nil, Kit{}, ErrKit
		}
		keys = append(keys, key)
	}
	set, err := dsse.NewKeySet(keys...)
	if err != nil {
		return nil, Kit{}, ErrKit
	}
	shape, err := schema.CompileWithFormats("", desiredSchema, commonSchema)
	if err != nil {
		return nil, Kit{}, ErrKit
	}
	now, err := time.Parse(time.RFC3339Nano, kit.Now)
	if err != nil {
		return nil, Kit{}, ErrKit
	}
	runner := &Runner{
		verifier: dsse.NewVerifier(set), pt: dsse.PayloadType(kit.PayloadType), shape: shape, now: now,
		last: kit.LastSequence, seen: kit.SeenNonces,
	}
	return runner, kit, nil
}

func refuse(code, class string) Verdict {
	return Verdict{Verdict: Refuse, Code: code, Class: class}
}

// Check gives the verdict of one input. The verifier refuses a payload that is not JSON as a malformed envelope, so
// the document checks read JSON.
func (r *Runner) Check(raw string) Verdict {
	payload, err := r.verifier.Verify([]byte(raw), r.pt)
	if err != nil {
		code := dsse.CodeMalformedEnvelope
		var refusal *dsse.Refusal
		if errors.As(err, &refusal) {
			code = refusal.Code
		}
		return refuse(string(code), ClassSignature)
	}
	var decoded any
	decodeErr := json.Unmarshal(payload, &decoded)
	if problems := r.shape.Validate(decoded); decodeErr == nil && len(problems) > 0 {
		return shapeVerdict(problems)
	}
	var fresh egret.Freshness
	if decodeErr != nil || json.Unmarshal(payload, &fresh) != nil {
		return refuse(egret.ErrShape.Code, ClassDocument)
	}
	return r.freshVerdict(fresh)
}

func shapeVerdict(problems []schema.Problem) Verdict {
	for _, p := range problems {
		if strings.HasPrefix(p.Pointer, "/actions") {
			return refuse(CodeActionOffList, ClassAction)
		}
	}
	return refuse(egret.ErrShape.Code, ClassDocument)
}

func (r *Runner) freshVerdict(fresh egret.Freshness) Verdict {
	if err := fresh.Within(r.now, egret.MaxLifetime); err != nil {
		var refusal egret.Refusal
		if errors.As(err, &refusal) && refusal == egret.ErrWindow {
			return refuse(egret.ErrWindow.Code, ClassDocument)
		}
		return refuse(egret.ErrShape.Code, ClassDocument)
	}
	if slices.Contains(r.seen, fresh.Nonce) {
		return refuse(egret.ErrReplay.Code, ClassReplay)
	}
	if fresh.Sequence <= r.last {
		return refuse(egret.ErrOlder.Code, ClassDocument)
	}
	return Verdict{Verdict: Accept}
}
