package egret

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The headers every outbound call carries and the connector's descriptive User-Agent.
const (
	userAgent         = "Baori-Connector/1 (+https://baori.ai)"
	headerUserAgent   = "User-Agent"
	headerIdempotency = "Idempotency-Key"
	headerContract    = "Baori-Contract-Version"
	headerRetryAfter  = "Retry-After"
	contentType       = "application/json"
)

// MaxReply is the largest sync reply the connector reads: room for the signed documents and, since sync-reply 1.1.0,
// a release bundle and an approval bundle of at most 1.4 MB each in base64. A longer reply does not read.
const MaxReply = 4 << 20

// Client is the outbound-only HTTPS client to Egret. It holds the DSSE signer of the server key every sync call is
// signed with, names the contract version and an idempotency key, limits the body it reads, and honours Retry-After.
// It refuses a non-HTTPS address.
type Client struct {
	base   *url.URL
	signer dsse.Signer
	http   *http.Client
	clock  seams.Clock
	nonce  func() string
}

// NewClient returns a client over an HTTPS base address. A non-HTTPS address is refused: the connector is outbound over
// HTTPS alone.
func NewClient(base string, key *ecdsa.PrivateKey, clock seams.Clock, httpClient *http.Client,
	nonce func() string,
) (*Client, error) {
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme != "https" {
		return nil, ErrRefused
	}
	signer, err := ServerSigner(key)
	if err != nil {
		return nil, ErrRefused
	}
	return &Client{base: parsed, signer: signer, http: httpClient, clock: clock, nonce: nonce}, nil
}

// Reply is what Egret answers a sync with: the next interval, whether a person is waiting so a fast window opens, a
// reconcile ask that rides the reply over the outbound-only link so no inbound connection is opened, whether a sync or
// document was dropped so the connector catches up, the signed desired state, permission snapshot, calls list, key
// rotation and trusted root, the contract version, and a Retry-After the client honours over everything else. The
// reply itself is not signed: each document is a DSSE envelope, held as its exact JSON text and verified with its own
// payload type before anything reads it. A document sent as a JSON string, such as a compact JWS, is held as that
// string, so its verification refuses it with jws-refused. Since sync-reply 1.1.0 it may carry the exact bytes of the
// release's Sigstore bundle and of a production approval statement's bundle, standard base64 on the wire; Egret only
// carries them and cannot forge them, and the release gate checks them before anything runs. It is the
// sync-reply.json shape of the connector protocol.
type Reply struct {
	IntervalSeconds int    `json:"interval_seconds"`
	Fast            bool   `json:"fast"`
	Reconcile       bool   `json:"reconcile"`
	Dropped         bool   `json:"dropped"`
	Desired         string `json:"desired,omitempty"`
	Snapshot        string `json:"snapshot,omitempty"`
	Calls           string `json:"calls,omitempty"`
	KeyRotation     string `json:"key_rotation,omitempty"`
	TrustedRoot     string `json:"trusted_root,omitempty"`
	ContractVersion string `json:"contract_version"`
	ReleaseBundle   []byte `json:"release_bundle,omitempty"`
	ApprovalBundle  []byte `json:"approval_bundle,omitempty"`
	RetryAfter      int    `json:"-"`
	status          int
}

// replyWire is the reply as it travels, each document as raw JSON.
type replyWire struct {
	IntervalSeconds int             `json:"interval_seconds"`
	Fast            bool            `json:"fast"`
	Reconcile       bool            `json:"reconcile"`
	Dropped         bool            `json:"dropped"`
	Desired         json.RawMessage `json:"desired,omitempty"`
	Snapshot        json.RawMessage `json:"snapshot,omitempty"`
	Calls           json.RawMessage `json:"calls,omitempty"`
	KeyRotation     json.RawMessage `json:"key_rotation,omitempty"`
	TrustedRoot     json.RawMessage `json:"trusted_root,omitempty"`
	ContractVersion string          `json:"contract_version"`
	ReleaseBundle   []byte          `json:"release_bundle,omitempty"`
	ApprovalBundle  []byte          `json:"approval_bundle,omitempty"`
}

// MarshalJSON writes each document as the envelope object it holds, or as a string when it holds no JSON object.
func (r Reply) MarshalJSON() ([]byte, error) {
	return json.Marshal(replyWire{
		IntervalSeconds: r.IntervalSeconds, Fast: r.Fast, Reconcile: r.Reconcile, Dropped: r.Dropped,
		Desired: documentWire(r.Desired), Snapshot: documentWire(r.Snapshot), Calls: documentWire(r.Calls),
		KeyRotation: documentWire(r.KeyRotation), TrustedRoot: documentWire(r.TrustedRoot),
		ContractVersion: r.ContractVersion, ReleaseBundle: r.ReleaseBundle, ApprovalBundle: r.ApprovalBundle,
	})
}

// UnmarshalJSON reads each document as its exact JSON text, or the text of a JSON string.
func (r *Reply) UnmarshalJSON(data []byte) error {
	var wire replyWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	var texts [5]string
	for i, raw := range []json.RawMessage{wire.Desired, wire.Snapshot, wire.Calls, wire.KeyRotation, wire.TrustedRoot} {
		text, ok := documentText(raw)
		if !ok {
			return ErrShape
		}
		texts[i] = text
	}
	*r = Reply{
		IntervalSeconds: wire.IntervalSeconds, Fast: wire.Fast, Reconcile: wire.Reconcile, Dropped: wire.Dropped,
		Desired: texts[0], Snapshot: texts[1], Calls: texts[2], KeyRotation: texts[3], TrustedRoot: texts[4],
		ContractVersion: wire.ContractVersion, ReleaseBundle: wire.ReleaseBundle, ApprovalBundle: wire.ApprovalBundle,
		RetryAfter: r.RetryAfter, status: r.status,
	}
	return nil
}

func documentWire(text string) json.RawMessage {
	if text == "" {
		return nil
	}
	if trimmed := bytes.TrimSpace([]byte(text)); len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
		return json.RawMessage(text)
	}
	quoted, _ := json.Marshal(text)
	return quoted
}

// documentText gives a document's exact JSON text when it is an object, the text of a JSON string, or nothing for an
// absent document; any other JSON does not read.
func documentText(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", true
	}
	var text string
	switch raw[0] {
	case '"':
		return text, json.Unmarshal(raw, &text) == nil
	case '{':
		return string(raw), true
	}
	return "", false
}

// Nonce mints a fresh one-time number from the client's source, so the connector can key one logical update.
func (c *Client) Nonce() string {
	return c.nonce()
}

// Status is the HTTP status the reply came with.
func (r Reply) Status() int {
	return r.status
}

// Post sends a state-changing call to a path and reads the reply. The call body is the DSSE envelope the connector
// signed; the call must carry an idempotency key and the contract version and sit under the size limit.
func (c *Client) Post(ctx context.Context, call Call, path string) (Reply, error) {
	if err := call.Valid(); err != nil {
		return Reply{}, err
	}
	request, err := c.request(ctx, http.MethodPost, path, call)
	if err != nil {
		return Reply{}, err
	}
	answer, err := c.http.Do(request)
	if err != nil {
		return Reply{}, err
	}
	defer func() { _ = answer.Body.Close() }()
	return readReply(answer)
}

func (c *Client) request(ctx context.Context, method, path string, call Call) (*http.Request, error) {
	address := *c.base
	address.Path = path
	request, err := http.NewRequestWithContext(ctx, method, address.String(), bytes.NewReader(call.Body))
	if err != nil {
		return nil, err
	}
	request.Header.Set(headerUserAgent, userAgent)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set(headerIdempotency, call.IdempotencyKey)
	request.Header.Set(headerContract, call.ContractVersion)
	return request, nil
}

// refusedAnswer is what Egret answers a sync it refused with: the reason code and the sentence that says the fix.
type refusedAnswer struct {
	Code string `json:"code"`
}

// readReply reads a sync reply. A body that is not the reply shape is refused. An accepted reply whose contract
// version is not this connector's is refused with ErrContractVersion, so nothing in it is applied. A client error
// naming a C9 or signature code, such as jws-refused from an Egret that accepts DSSE alone, is that named refusal, so
// a refused sync is logged and counted and never reads as delivered.
func readReply(answer *http.Response) (Reply, error) {
	data, err := io.ReadAll(io.LimitReader(answer.Body, MaxReply))
	if err != nil {
		return Reply{}, err
	}
	if refusal, ok := refusedBy(answer.StatusCode, data); ok {
		return Reply{status: answer.StatusCode}, refusal
	}
	var reply Reply
	if len(data) > 0 {
		if err := json.Unmarshal(data, &reply); err != nil {
			return Reply{}, ErrRefused
		}
	}
	reply.status = answer.StatusCode
	reply.RetryAfter = retryAfter(answer.Header.Get(headerRetryAfter))
	if accepted(answer.StatusCode) && len(data) > 0 && reply.ContractVersion != ContractVersion {
		return Reply{status: answer.StatusCode}, ErrContractVersion
	}
	return reply, nil
}

// refusedBy reads a client error naming a C9 or signature code.
func refusedBy(status int, data []byte) (Refusal, bool) {
	var refused refusedAnswer
	if status < 400 || status >= 500 || json.Unmarshal(data, &refused) != nil || !namedCode(refused.Code) {
		return Refusal{}, false
	}
	return Refusal(refused), true
}

func namedCode(code string) bool {
	if IsSignatureCode(code) {
		return true
	}
	for _, named := range []Refusal{ErrWindow, ErrReplay, ErrOlder, ErrShape, ErrContractVersion} {
		if code == named.Code {
			return true
		}
	}
	return false
}

func accepted(status int) bool {
	return status >= 200 && status < 300
}

func retryAfter(header string) int {
	if header == "" {
		return 0
	}
	seconds, err := strconv.Atoi(header)
	if err != nil || seconds < 0 {
		return 0
	}
	return seconds
}
