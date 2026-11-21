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

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The headers every outbound call carries and the connector's descriptive User-Agent.
const (
	userAgent         = "Baori-Connector/1 (+https://baori.ai)"
	headerUserAgent   = "User-Agent"
	headerIdempotency = "Idempotency-Key"
	headerContract    = "Baori-Contract-Version"
	headerSignature   = "Baori-Signature"
	headerRetryAfter  = "Retry-After"
	contentType       = "application/json"
)

// Client is the outbound-only HTTPS client to Egret. It signs every request with the server key, names the contract
// version and an idempotency key, limits the body it reads, and honours Retry-After. It refuses a non-HTTPS address.
type Client struct {
	base  *url.URL
	key   *ecdsa.PrivateKey
	http  *http.Client
	clock seams.Clock
	nonce func() string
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
	return &Client{base: parsed, key: key, http: httpClient, clock: clock, nonce: nonce}, nil
}

// Reply is what Egret answers a sync with: the next interval, whether a person is waiting so a fast window opens, a
// reconcile ask that rides the reply over the outbound-only link so no inbound connection is opened, whether a sync or
// document was dropped so the connector catches up, the signed desired-state document and permission snapshot as
// compact JWS strings, the contract version, and a Retry-After the client honours over everything else. It is the
// sync-reply.json shape of the connector protocol.
type Reply struct {
	IntervalSeconds int    `json:"interval_seconds"`
	Fast            bool   `json:"fast"`
	Reconcile       bool   `json:"reconcile"`
	Dropped         bool   `json:"dropped"`
	Desired         string `json:"desired,omitempty"`
	Snapshot        string `json:"snapshot,omitempty"`
	Calls           string `json:"calls,omitempty"`
	ContractVersion string `json:"contract_version"`
	RetryAfter      int    `json:"-"`
	status          int
}

// Nonce mints a fresh one-time number from the client's source, so the connector can key one logical update.
func (c *Client) Nonce() string {
	return c.nonce()
}

// Status is the HTTP status the reply came with.
func (r Reply) Status() int {
	return r.status
}

// Post signs and sends a state-changing call to a path and reads the reply. The call must carry an idempotency key and
// the contract version and sit under the size limit.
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
	sig, err := SignRequest(c.key, method, path, call.Body, c.clock.Now(), c.nonce())
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(sig)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, method, address.String(), bytes.NewReader(call.Body))
	if err != nil {
		return nil, err
	}
	request.Header.Set(headerUserAgent, userAgent)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set(headerIdempotency, call.IdempotencyKey)
	request.Header.Set(headerContract, call.ContractVersion)
	request.Header.Set(headerSignature, string(encoded))
	return request, nil
}

// readReply reads a sync reply. A body that is not the reply shape, including documents that are not strings, is
// refused. An accepted reply whose contract version is not this connector's is refused with ErrContractVersion, so
// nothing in it is applied.
func readReply(answer *http.Response) (Reply, error) {
	data, err := io.ReadAll(io.LimitReader(answer.Body, MaxBody))
	if err != nil {
		return Reply{}, err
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
