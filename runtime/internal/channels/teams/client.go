package teams

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// Base is the Bot Connector service address the client posts cards through, on a host the package declares.
const Base = "https://smba.trafficmanager.net/teams/"

// answerLimit bounds what the client reads of an answer.
const answerLimit = 1 << 20

// ClientOptions wires the live client. AppID and Password read the bot's app id and client secret by their env keys
// through the config seam, at each token, and neither leaves the token request. Tenant is the connection's Microsoft
// tenant. Transport is the connection's egress, which reaches the package's hosts only, and Reach checks an
// activity's reply address through the same fence.
type ClientOptions struct {
	Transport http.RoundTripper
	AppID     func() string
	Password  func() string
	Tenant    string
	Reach     func(host string) error
	Base      string
	TokenURL  string
	Now       func() time.Time
}

// Client is the live Teams driver: it posts, updates and replies to cards through the customer's own Azure bot, with a
// client-credentials token held in memory.
type Client struct {
	http    *http.Client
	options ClientOptions
	reader  reader
	mu      sync.Mutex
	token   string
	until   time.Time
}

// NewClient returns a client.
func NewClient(options ClientOptions) *Client {
	if options.Base == "" {
		options.Base = Base
	}
	if options.TokenURL == "" {
		options.TokenURL = "https://login.microsoftonline.com/" + url.PathEscape(options.Tenant) + "/oauth2/v2.0/token"
	}
	return &Client{
		http: &http.Client{Transport: options.Transport}, options: options,
		reader: reader{tenant: options.Tenant, reach: options.Reach},
	}
}

type answer struct {
	ID       string `json:"id"`
	Activity string `json:"activityId"`
}

// failure is the reason of a refused call: a refused token, a removed bot or a missing conversation is permanent, a
// rate limit waits as Retry-After names.
func failure(response *http.Response) error {
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return &channels.SendError{Reason: "unauthorized", Permanent: true}
	case http.StatusNotFound:
		return &channels.SendError{Reason: "conversation_not_found", Permanent: true}
	case http.StatusTooManyRequests:
		seconds, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		return &channels.SendError{Reason: "ratelimited", RetryAfter: time.Duration(seconds) * time.Second}
	default:
		return &channels.SendError{Reason: "status_" + strconv.Itoa(response.StatusCode)}
	}
}

func (c *Client) call(ctx context.Context, method, path string, body any) (answer, error) {
	token, err := c.bearer(ctx)
	if err != nil {
		return answer{}, err
	}
	request, err := http.NewRequestWithContext(ctx, method, c.options.Base+path, bytes.NewReader(encoded(body)))
	if err != nil {
		return answer{}, fmt.Errorf("building the %s call: %w", path, err)
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := c.http.Do(request)
	if err != nil {
		return answer{}, &channels.SendError{Reason: "unreachable"}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return answer{}, failure(response)
	}
	var got answer
	if err := json.NewDecoder(io.LimitReader(response.Body, answerLimit)).Decode(&got); err != nil {
		return answer{}, &channels.SendError{Reason: "unreadable_answer"}
	}
	return got, nil
}

// Post creates the card's own thread in the channel and gives the thread's conversation id as its reference.
func (c *Client) Post(ctx context.Context, to string, card channels.Card) (string, error) {
	got, err := c.call(ctx, http.MethodPost, "v3/conversations", postOf(to, c.options.Tenant, card))
	if err != nil {
		return "", err
	}
	return threadOf(got), nil
}

// Update replaces the card in its thread.
func (c *Client) Update(ctx context.Context, ref string, card channels.Card) error {
	_, err := c.call(ctx, http.MethodPut, activityPath(ref), updateOf(ref, card))
	return err
}

// Reply sends a message into a card's thread.
func (c *Client) Reply(ctx context.Context, ref, words string) error {
	_, err := c.call(ctx, http.MethodPost, conversationPath(ref), message(words))
	return err
}

// Ephemeral sends a personal message to the person by their directory id, never a message in the thread. The desk
// answers a Teams press in its invoke instead, so this is the reply when no invoke waits.
func (c *Client) Ephemeral(ctx context.Context, _, user, words string) error {
	_, err := c.call(ctx, http.MethodPost, "v3/conversations", c.personal(user, message(words)))
	return err
}

// OpenChange sends the person a personal message whose button opens the change form, since a dialog opens only as the
// answer to an invoke.
func (c *Client) OpenChange(ctx context.Context, trigger string, card channels.Card) error {
	_, err := c.call(ctx, http.MethodPost, "v3/conversations", c.personal(trigger, changeMessage(card)))
	return err
}

func (c *Client) personal(member string, activity block) block {
	return personalOf(c.options.AppID(), member, c.options.Tenant, activity)
}

// Pressed reads a verified press.
func (c *Client) Pressed(body []byte) (channels.Press, error) {
	return c.reader.pressed(body)
}

// FieldErrors answers a change that cannot be taken.
func (c *Client) FieldErrors(problems map[string]string) []byte {
	return FieldErrors(problems)
}

// Said answers a press for its presser only.
func (c *Client) Said(press channels.Press, text string) []byte {
	return Said(press, text)
}

// Form answers a change press with the change form.
func (c *Client) Form(card channels.Card) []byte {
	return Form(card)
}

func activityPath(ref string) string {
	_, id, _ := strings.Cut(ref, threadMark)
	return conversationPath(ref) + "/" + url.PathEscape(id)
}

func conversationPath(ref string) string {
	return "v3/conversations/" + url.PathEscape(ref) + "/activities"
}
