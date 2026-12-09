package egret

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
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

// MaxReply is the largest sync reply the connector reads: room for the Egret statement and a key rotation. A longer
// reply does not read.
const MaxReply = 1 << 20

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
func NewClient(base string, key cryptojob.PrivateKey, clock seams.Clock, httpClient *http.Client,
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

// ErrFieldRefused is the refusal of a sync reply carrying a field the trimmed C9 removed (AF-D164): desired state, the
// trusted root, a release or approval bundle, calls or a permission snapshot. Nothing in such a reply is applied, and
// the refusal is counted in observed state c9_refused.fields.
var ErrFieldRefused = Refusal{Code: "c9-field-refused"}

// removedFields are the sync-reply fields C9 no longer carries; desired state, the trusted root and the bundles travel
// only on the runtime road, config versions likewise, and permission snapshots only inside the Egret statement.
func removedFields() []string {
	return []string{"desired", "trusted_root", "release_bundle", "approval_bundle", "calls", "snapshot", "config"}
}

// Reply is what Egret answers a sync with (C9 down, AF-D164): the next interval, whether a person is waiting so a fast
// window opens, a reconcile ask that rides the reply over the outbound-only link so no inbound connection is opened,
// whether a sync or document was dropped so the connector catches up, the signed Egret statement, a signed rotation of
// the statement key, the contract version, and a Retry-After the client honours over everything else. Nothing in a
// reply can start, stop or change a release. The reply itself is not signed: each document is a DSSE envelope, held
// as its exact JSON text and verified with its own payload type before anything reads it. A document sent as a JSON
// string, such as a compact JWS, is held as that string, so its verification refuses it with jws-refused. A reply
// carrying a removed field is refused whole with ErrFieldRefused. Renewed store agent licences Egret relays ride as
// DSSE envelopes too, each held as its exact JSON text, at most MaxLicences of them; Egret only carries them and the
// runtime verifies each against its own key. Egret's audit batch rides as its exact JSON object in Audit, as Egret's
// AuditBatch writes it ({contract_version, answer, company, first_sequence, last_sequence, settings_version, events}),
// at most MaxAuditEvents events; the runtime checks its chain and answers with observed state audit_confirmation. It is
// the sync-reply.json shape.
type Reply struct {
	IntervalSeconds int             `json:"interval_seconds"`
	Fast            bool            `json:"fast"`
	Reconcile       bool            `json:"reconcile"`
	Dropped         bool            `json:"dropped"`
	Statement       string          `json:"statement,omitempty"`
	KeyRotation     string          `json:"key_rotation,omitempty"`
	Licences        []string        `json:"licences,omitempty"`
	Audit           json.RawMessage `json:"audit,omitempty"`
	ContractVersion string          `json:"contract_version"`
	RetryAfter      int             `json:"-"`
	status          int
}

// MaxLicences is the most licence envelopes one sync reply carries, sync-reply.json licences.maxItems.
const MaxLicences = 64

// replyWire is the reply as it travels, each document as raw JSON.
type replyWire struct {
	IntervalSeconds int               `json:"interval_seconds"`
	Fast            bool              `json:"fast"`
	Reconcile       bool              `json:"reconcile"`
	Dropped         bool              `json:"dropped"`
	Statement       json.RawMessage   `json:"statement,omitempty"`
	KeyRotation     json.RawMessage   `json:"key_rotation,omitempty"`
	Licences        []json.RawMessage `json:"licences,omitempty"`
	Audit           json.RawMessage   `json:"audit,omitempty"`
	ContractVersion string            `json:"contract_version"`
}

// MarshalJSON writes each document as the envelope object it holds, or as a string when it holds no JSON object.
func (r Reply) MarshalJSON() ([]byte, error) {
	return json.Marshal(replyWire{
		IntervalSeconds: r.IntervalSeconds, Fast: r.Fast, Reconcile: r.Reconcile, Dropped: r.Dropped,
		Statement: documentWire(r.Statement), KeyRotation: documentWire(r.KeyRotation),
		Licences: licencesWire(r.Licences), Audit: r.Audit, ContractVersion: r.ContractVersion,
	})
}

func licencesWire(licences []string) []json.RawMessage {
	if len(licences) == 0 {
		return nil
	}
	out := make([]json.RawMessage, 0, len(licences))
	for _, licence := range licences {
		out = append(out, documentWire(licence))
	}
	return out
}

// licencesText gives each licence envelope's exact JSON text. A licence that is not an envelope object, an empty
// list or more than MaxLicences does not read.
func licencesText(raw []json.RawMessage, present bool) ([]string, bool) {
	if !present {
		return nil, true
	}
	if len(raw) == 0 || len(raw) > MaxLicences {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, one := range raw {
		if len(one) == 0 || one[0] != '{' {
			return nil, false
		}
		out = append(out, string(one))
	}
	return out, true
}

// UnmarshalJSON reads each document as its exact JSON text, or the text of a JSON string. A reply naming a removed
// field, even as null, is ErrFieldRefused.
func (r *Reply) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, removed := range removedFields() {
		if _, ok := fields[removed]; ok {
			return ErrFieldRefused
		}
	}
	var wire replyWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	statement, ok := documentText(wire.Statement)
	rotation, rotationOK := documentText(wire.KeyRotation)
	licences, licencesOK := licencesText(wire.Licences, fields["licences"] != nil)
	if !ok || !rotationOK || !licencesOK || !asks.Bounded(wire.Audit) {
		return ErrShape
	}
	*r = Reply{
		IntervalSeconds: wire.IntervalSeconds, Fast: wire.Fast, Reconcile: wire.Reconcile, Dropped: wire.Dropped,
		Statement: statement, KeyRotation: rotation, Licences: licences, Audit: wire.Audit,
		ContractVersion: wire.ContractVersion, RetryAfter: r.RetryAfter, status: r.status,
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

// readReply reads a sync reply. A body that is not the reply shape is refused; one carrying a removed field is
// ErrFieldRefused, so it is logged and counted. An accepted reply whose contract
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
	reply, err := replyOf(data)
	if errors.Is(err, ErrFieldRefused) {
		return Reply{status: answer.StatusCode}, ErrFieldRefused
	}
	if err != nil {
		return Reply{}, ErrRefused
	}
	reply.status = answer.StatusCode
	reply.RetryAfter = retryAfter(answer.Header.Get(headerRetryAfter))
	if accepted(answer.StatusCode) && len(data) > 0 && reply.ContractVersion != ContractVersion {
		return Reply{status: answer.StatusCode}, ErrContractVersion
	}
	return reply, nil
}

// replyOf reads a reply body; an empty body is the zero reply.
func replyOf(data []byte) (Reply, error) {
	var reply Reply
	if len(data) == 0 {
		return reply, nil
	}
	err := json.Unmarshal(data, &reply)
	return reply, err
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

// NewHTTPClient is the HTTPS client the Baori server reaches Egret with (egretClient), for a caller outside this
// package that sends to Egret, such as the enrol part.
func NewHTTPClient(ca string) (*http.Client, error) {
	return egretClient(ca)
}

// egretClient is the HTTPS client Egret is reached with, built through the Baori fence constructor (transit.ForBaori,
// C12): TLS 1.3 only with the suite's key exchange, so an Egret offering less fails at the handshake instead of
// downgrading, and each connection's agreement is recorded as a Baori destination. It trusts the system roots, or the
// one CA a deployment pins, given as PEM or as base64 of the PEM.
func egretClient(ca string) (*http.Client, error) {
	pool, err := egretRoots(ca)
	if err != nil {
		return nil, err
	}
	s, err := loadSuite()
	if err != nil {
		return nil, fmt.Errorf("the crypto suite does not load, so the Egret client cannot be set up: %w", err)
	}
	config, err := transit.ForBaori(s, pool)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, TLSClientConfig: transit.Watch(config, transit.ClassBaori, nil),
		ForceAttemptHTTP2: true,
	}
	return &http.Client{Transport: transport, Timeout: 30 * time.Second}, nil
}

// egretRoots is the one CA a deployment pins, or nil for the system roots.
func egretRoots(ca string) (*x509.CertPool, error) {
	if ca == "" {
		return nil, nil
	}
	pemBytes := []byte(ca)
	if !strings.HasPrefix(ca, "-----") {
		decoded, err := base64.StdEncoding.DecodeString(ca)
		if err != nil {
			return nil, fmt.Errorf("the Egret CA is neither PEM nor base64: %w", err)
		}
		pemBytes = decoded
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("the Egret CA holds no certificate")
	}
	return pool, nil
}
