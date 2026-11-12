package slack

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// fakeChannel is the channel id every card the fake posts lands in.
const fakeChannel = "C0FAKE"

// Sent is one call the fake received: the Slack method and the body it would have sent, the message reference and,
// for a reply only the presser sees, the user.
type Sent struct {
	Method string
	Ref    string
	User   string
	Body   []byte
}

// Fake is the Slack fake. It records every card posted, updated, replied to and every modal opened, gives the
// failures a test sets before any call, and builds signed presses of its cards.
type Fake struct {
	mu       sync.Mutex
	sent     []Sent
	posted   int
	failures []error
	expired  bool
}

// NewFake returns a fake with nothing sent.
func NewFake() *Fake {
	return &Fake{}
}

// FailPosts makes the next posts fail with these errors, one each, in order.
func (f *Fake) FailPosts(failures ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, failures...)
}

// ExpireTriggers makes every modal fail to open, as when Slack's trigger id ran out.
func (f *Fake) ExpireTriggers() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expired = true
}

// Sent lists every call so far, in order.
func (f *Fake) Sent() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Sent{}, f.sent...)
}

func (f *Fake) record(sent Sent) {
	f.sent = append(f.sent, sent)
}

// Post records chat.postMessage of a card and gives its reference, or the next failure set.
func (f *Fake) Post(_ context.Context, to string, card channels.Card) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.failures) > 0 {
		failure := f.failures[0]
		f.failures = f.failures[1:]
		return "", failure
	}
	f.posted++
	ref := fmt.Sprintf("%s:1793714400.%06d", fakeChannel, f.posted)
	f.record(Sent{Method: "chat.postMessage", Ref: ref, Body: encoded(Message(to, card))})
	return ref, nil
}

// Update records chat.update of a card.
func (f *Fake) Update(_ context.Context, ref string, card channels.Card) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(Sent{Method: "chat.update", Ref: ref, Body: encoded(updateOf(ref, card))})
	return nil
}

// Reply records a message in a card's thread.
func (f *Fake) Reply(_ context.Context, ref, words string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(Sent{Method: "chat.postMessage", Ref: ref, Body: encoded(replyOf(ref, words))})
	return nil
}

// Ephemeral records a reply only the presser sees.
func (f *Fake) Ephemeral(_ context.Context, ref, user, words string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(Sent{Method: "chat.postEphemeral", Ref: ref, User: user, Body: encoded(ephemeralOf(ref, user, words))})
	return nil
}

// OpenChange records views.open of the change modal, or fails as an expired trigger id.
func (f *Fake) OpenChange(_ context.Context, trigger string, card channels.Card) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.expired {
		return &channels.SendError{Reason: "expired_trigger_id", Permanent: true}
	}
	f.record(Sent{Method: "views.open", Body: encoded(Modal(trigger, card))})
	return nil
}

// Pressed reads a verified press.
func (f *Fake) Pressed(body []byte) (channels.Press, error) {
	return Pressed(body)
}

// FieldErrors answers a submission that cannot be taken.
func (f *Fake) FieldErrors(problems map[string]string) []byte {
	return FieldErrors(problems)
}

// Fixture builds a press as Slack sends it, form-encoded and signed with the secret at the time given.
func (f *Fake) Fixture(press channels.Press, secret string, at time.Time) (http.Header, []byte) {
	body := Body(press)
	return Sign(secret, at, body), body
}

// Body is a press as Slack's interactivity request body: payload=<JSON>.
func Body(press channels.Press) []byte {
	p := block{"user": block{"id": press.User}, "trigger_id": press.Trigger}
	value := press.Approval + ":" + strconv.Itoa(press.Revision)
	switch press.Kind {
	case channels.PressSubmit, channels.PressClosed:
		values := block{}
		for field, given := range press.Change {
			values[field] = block{keyValue: block{keyType: "plain_text_input", keyValue: given}}
		}
		p[keyType] = map[bool]string{true: "view_submission", false: viewClosed}[press.Kind == channels.PressSubmit]
		p["view"] = block{"callback_id": changeCallback, "private_metadata": value, "state": block{"values": values}}
	default:
		channel, ts, _ := cutRef(press.Ref)
		p[keyType] = "block_actions"
		p["container"] = block{"channel_id": channel, "message_ts": ts}
		p["actions"] = []any{block{keyAction: press.Kind, keyValue: value}}
	}
	return []byte(url.Values{"payload": {string(encoded(p))}}.Encode())
}

// Sign gives the headers Slack signs a request with: v0, the timestamp and the raw body under the signing secret.
func Sign(secret string, at time.Time, body []byte) http.Header {
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + stamp + ":"))
	mac.Write(body)
	header := http.Header{}
	header.Set("X-Slack-Request-Timestamp", stamp)
	header.Set("X-Slack-Signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
	header.Set("Content-Type", "application/x-www-form-urlencoded")
	return header
}
