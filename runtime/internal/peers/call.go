package peers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// maxReply is the most of a reply a caller reads.
const maxReply = 1 << 20

// clientWait is the longest a caller waits for a reply: the 25 s rule and a margin for the network, so a callee that
// breaks the rule is an error and never a hang.
const clientWait = AnswerWithin + 5*time.Second

// The refusals of a call before it is sent.
var (
	ErrNotHTTPS = errors.New("a call between agents goes over HTTPS only")
	ErrNoKey    = errors.New("a call between agents carries an idempotency key")
	ErrNoPeer   = errors.New("no key is known for the callee, so its reply cannot be checked")
)

// Caller makes calls between agents from this runtime: its environment, the key it signs with, the HTTPS client, the
// clock, the source of one-time numbers, and where it reads a callee's key from. PeerKey is the signed list's KeyOf
// and nothing else: the callee key is the caller_key of a line naming the callee as caller, a key-only line with no
// entries for a callee that never calls, so the one trust root is the list Egret signs (D-01M7Z788E4DCHFCQZH1ED8AJ1N).
type Caller struct {
	Environment string
	Key         cryptojob.PrivateKey
	Client      *http.Client
	Clock       func() time.Time
	Nonce       func() string
	PeerKey     func(environment string) (cryptojob.PublicKeys, bool)
	// Logger is told the sentence when a reply is refused for its suite version. Nil logs nothing.
	Logger *slog.Logger
}

// Peer is a runtime to call: its environment and its HTTPS origin.
type Peer struct {
	Environment string
	Address     string
}

// Reply is the callee's verified answer: its status, its body, and whether an earlier call with the same key started
// the run. A 202 carries the run id and the way to follow in its body.
type Reply struct {
	Status   int
	Body     []byte
	Replayed bool
}

// Accepted says the callee started the run and the caller follows it instead of waiting.
func (r Reply) Accepted() bool {
	return r.Status == http.StatusAccepted
}

// RunID reads the run id a reply names.
func (r Reply) RunID() string {
	var body struct {
		RunID string `json:"runId"`
	}
	_ = json.Unmarshal(r.Body, &body)
	return body.RunID
}

// Call sends one call to an entry of a peer, signed with nonce and time, and gives the reply once its signature checks
// under the callee's key. A retry sends the same idempotency key, so the callee starts one run.
func (c *Caller) Call(ctx context.Context, peer Peer, entry string, body []byte, key string) (Reply, error) {
	address, err := url.Parse(peer.Address)
	if err != nil || address.Scheme != "https" {
		return Reply{}, ErrNotHTTPS
	}
	if key == "" {
		return Reply{}, ErrNoKey
	}
	public, known := c.PeerKey(peer.Environment)
	if !known {
		return Reply{}, ErrNoPeer
	}
	sig, err := egret.SignRequest(c.Key, egret.Suite(), http.MethodPost, target(peer.Environment, entry), body,
		c.Clock(), c.Nonce())
	if err != nil {
		return Reply{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, clientWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(peer.Address, "/")+Prefix+EntryName(entry), bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	c.headers(request.Header, sig, key)
	return c.send(request, public, sig)
}

func (c *Caller) headers(header http.Header, sig egret.Signature, key string) {
	header.Set("Content-Type", "application/json")
	header.Set("Prefer", "wait=25")
	header.Set(EnvironmentHeader, c.Environment)
	header.Set(door.IdempotencyKey, key)
	_ = sig.SetHeaders(header)
}

func (c *Caller) send(request *http.Request, public cryptojob.PublicKeys, sig egret.Signature) (Reply, error) {
	response, err := c.Client.Do(request)
	if err != nil {
		return Reply{}, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxReply))
	if err != nil {
		return Reply{}, err
	}
	if err := verifyReply(public, response.Header, response.StatusCode, body, sig, c.Clock()); err != nil {
		if c.Logger != nil && errors.Is(err, cryptojob.ErrBelowFloor) {
			c.Logger.Warn("a reply between agents was refused", slog.String("callee", sig.Path), slog.String("why", err.Error()))
		}
		return Reply{}, err
	}
	return Reply{
		Status: response.StatusCode, Body: body, Replayed: response.Header.Get(door.Replayed) == "true",
	}, nil
}
