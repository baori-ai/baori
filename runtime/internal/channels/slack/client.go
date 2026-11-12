package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// Base is Slack's Web API address, the one host the client reaches.
const Base = "https://slack.com/api/"

// answerLimit bounds what the client reads of an answer.
const answerLimit = 1 << 20

// ClientOptions wires the live client. Token reads the bot token by its env key through the config seam, at each call,
// and the token never leaves the Authorization header. Transport is the connection's egress, which reaches slack.com
// only.
type ClientOptions struct {
	Transport http.RoundTripper
	Token     func() string
	Base      string
}

// Client is the live Slack driver: chat.postMessage, chat.update, chat.postEphemeral and views.open through the
// customer's own Slack app.
type Client struct {
	http  *http.Client
	token func() string
	base  string
}

// NewClient returns a client.
func NewClient(options ClientOptions) *Client {
	base := options.Base
	if base == "" {
		base = Base
	}
	return &Client{http: &http.Client{Transport: options.Transport}, token: options.Token, base: base}
}

type answer struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	Channel string `json:"channel"`
	TS      string `json:"ts"`
}

// permanent are the answers no retry changes: a token revoked or wrong, the app removed or a scope missing.
func permanent(reason string) bool {
	switch reason {
	case "invalid_auth", "not_authed", "token_revoked", "token_expired", "account_inactive", "missing_scope",
		"not_in_channel", "channel_not_found", "is_archived", "app_uninstalled", "expired_trigger_id":
		return true
	default:
		return false
	}
}

func (c *Client) call(ctx context.Context, method string, body any) (answer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+method, bytes.NewReader(encoded(body)))
	if err != nil {
		return answer{}, fmt.Errorf("building the %s call: %w", method, err)
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Authorization", "Bearer "+c.token())
	response, err := c.http.Do(request)
	if err != nil {
		return answer{}, &channels.SendError{Reason: "unreachable"}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusTooManyRequests {
		seconds, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		return answer{}, &channels.SendError{Reason: "ratelimited", RetryAfter: time.Duration(seconds) * time.Second}
	}
	if response.StatusCode != http.StatusOK {
		return answer{}, &channels.SendError{Reason: "status_" + strconv.Itoa(response.StatusCode)}
	}
	var got answer
	if err := json.NewDecoder(io.LimitReader(response.Body, answerLimit)).Decode(&got); err != nil {
		return answer{}, &channels.SendError{Reason: "unreadable_answer"}
	}
	if !got.OK {
		return answer{}, &channels.SendError{Reason: got.Error, Permanent: permanent(got.Error)}
	}
	return got, nil
}

// Post sends chat.postMessage of a card and gives channel:ts as its reference.
func (c *Client) Post(ctx context.Context, to string, card channels.Card) (string, error) {
	got, err := c.call(ctx, "chat.postMessage", Message(to, card))
	if err != nil {
		return "", err
	}
	return got.Channel + ":" + got.TS, nil
}

// Update sends chat.update of a card.
func (c *Client) Update(ctx context.Context, ref string, card channels.Card) error {
	_, err := c.call(ctx, "chat.update", updateOf(ref, card))
	return err
}

// Reply sends a message into a card's thread.
func (c *Client) Reply(ctx context.Context, ref, words string) error {
	_, err := c.call(ctx, "chat.postMessage", replyOf(ref, words))
	return err
}

// Ephemeral sends chat.postEphemeral, a reply only the presser sees, never a message in the thread.
func (c *Client) Ephemeral(ctx context.Context, ref, user, words string) error {
	_, err := c.call(ctx, "chat.postEphemeral", ephemeralOf(ref, user, words))
	return err
}

// OpenChange sends views.open of the change modal with the press's trigger id.
func (c *Client) OpenChange(ctx context.Context, trigger string, card channels.Card) error {
	_, err := c.call(ctx, "views.open", Modal(trigger, card))
	return err
}

// Pressed reads a verified press.
func (c *Client) Pressed(body []byte) (channels.Press, error) {
	return Pressed(body)
}

// FieldErrors answers a submission that cannot be taken.
func (c *Client) FieldErrors(problems map[string]string) []byte {
	return FieldErrors(problems)
}

func cutRef(ref string) (string, string, bool) {
	return strings.Cut(ref, ":")
}

func updateOf(ref string, card channels.Card) block {
	channel, ts, _ := cutRef(ref)
	return block{keyChannel: channel, "ts": ts, keyText: fallback(card), keyBlocks: Blocks(card)}
}

func replyOf(ref, words string) block {
	channel, ts, _ := cutRef(ref)
	return block{keyChannel: channel, "thread_ts": ts, keyText: words}
}

func ephemeralOf(ref, user, words string) block {
	channel, _, _ := cutRef(ref)
	return block{keyChannel: channel, "user": user, keyText: words}
}
