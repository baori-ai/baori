package teams

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The fake's own names: the thread every card it posts lands in, the reply address its presses carry, the id of the
// key it signs them with, and the size of that key, made for the process.
const (
	fakeThread  = "19:fake@thread.tacv2"
	FakeService = "https://smba.trafficmanager.net/teams/"
	fakeKeyID   = "fake-kid"
	fakeKeySize = 2048
)

// Sent is one call the fake received: what it would have sent to the Bot Connector, the card's reference and, for a
// personal message, the person.
type Sent struct {
	Method string
	Ref    string
	User   string
	Body   []byte
}

// FakeOptions wires a fake: the connection's tenant, the check of a reply address through its fence, and the key its
// presses are signed with, one made for the fake when none is given.
type FakeOptions struct {
	Tenant string
	Reach  func(host string) error
	Key    *rsa.PrivateKey
}

// Fake is the Teams fake. It records every card posted, updated, replied to and every personal message, gives the
// failures a test sets before any call, and builds signed presses of its cards under its own key.
type Fake struct {
	mu       sync.Mutex
	sent     []Sent
	posted   int
	failures []error
	reader   reader
	tenant   string
	key      *rsa.PrivateKey
}

// NewFake returns a fake with nothing sent.
func NewFake(options FakeOptions) (*Fake, error) {
	key := options.Key
	if key == nil {
		made, err := rsa.GenerateKey(rand.Reader, fakeKeySize)
		if err != nil {
			return nil, fmt.Errorf("making the Teams fake's key: %w", err)
		}
		key = made
	}
	return &Fake{reader: reader{tenant: options.Tenant, reach: options.Reach}, tenant: options.Tenant, key: key}, nil
}

// FailPosts makes the next posts fail with these errors, one each, in order.
func (f *Fake) FailPosts(failures ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, failures...)
}

// Sent lists every call so far, in order.
func (f *Fake) Sent() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Sent{}, f.sent...)
}

func (f *Fake) record(sent Sent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent)
	return nil
}

// Post records the start of a card's thread and gives its reference, or the next failure set.
func (f *Fake) Post(_ context.Context, to string, card channels.Card) (string, error) {
	f.mu.Lock()
	if len(f.failures) > 0 {
		failure := f.failures[0]
		f.failures = f.failures[1:]
		f.mu.Unlock()
		return "", failure
	}
	f.posted++
	ref := fmt.Sprintf("%s%s%d", fakeThread, threadMark, 1793714400000+f.posted)
	f.mu.Unlock()
	return ref, f.record(Sent{Method: "post", Ref: ref, Body: encoded(postOf(to, f.tenant, card))})
}

// Update records the card replaced in its thread.
func (f *Fake) Update(_ context.Context, ref string, card channels.Card) error {
	return f.record(Sent{Method: "update", Ref: ref, Body: encoded(updateOf(ref, card))})
}

// Reply records a message in a card's thread.
func (f *Fake) Reply(_ context.Context, ref, words string) error {
	return f.record(Sent{Method: "reply", Ref: ref, Body: encoded(message(words))})
}

// Ephemeral records a personal message to the person.
func (f *Fake) Ephemeral(_ context.Context, ref, user, words string) error {
	body := personalOf("fake-app", user, f.tenant, message(words))
	return f.record(Sent{Method: "personal", Ref: ref, User: user, Body: encoded(body)})
}

// OpenChange records a personal message holding the change button.
func (f *Fake) OpenChange(_ context.Context, trigger string, card channels.Card) error {
	body := personalOf("fake-app", trigger, f.tenant, changeMessage(card))
	return f.record(Sent{Method: "form", User: trigger, Body: encoded(body)})
}

// Pressed reads a verified press.
func (f *Fake) Pressed(body []byte) (channels.Press, error) {
	return f.reader.pressed(body)
}

// FieldErrors answers a change that cannot be taken.
func (f *Fake) FieldErrors(problems map[string]string) []byte {
	return FieldErrors(problems)
}

// Said answers a press for its presser only.
func (f *Fake) Said(press channels.Press, text string) []byte {
	return Said(press, text)
}

// Form answers a change press with the change form.
func (f *Fake) Form(card channels.Card) []byte {
	return Form(card)
}

// Body is a press as Teams sends it from the fake's tenant.
func (f *Fake) Body(press channels.Press) []byte {
	return Activity(press, f.tenant, FakeService)
}

// Keys gives the fake's published key, endorsed for Teams.
func (f *Fake) Keys(kid string) (signing.TeamsKey, error) {
	if kid != fakeKeyID {
		return signing.TeamsKey{}, ErrNoKey
	}
	return signing.TeamsKey{Public: &f.key.PublicKey, Endorsements: []string{keyTeams}}, nil
}

// Fixture builds a press as Teams sends it, with a Bot Framework token for the app id given, signed at the time given.
func (f *Fake) Fixture(press channels.Press, appID string, at time.Time) (http.Header, []byte) {
	return f.Token(appID, at, FakeService), f.Body(press)
}

// Token gives the headers of a press: a token signed under the fake's key for the app id and reply address given.
func (f *Fake) Token(appID string, at time.Time, serviceURL string) http.Header {
	token, err := signing.SignTeams(f.key, fakeKeyID, signing.TeamsClaims{
		Issuer: signing.TeamsIssuer, Audience: appID, ServiceURL: serviceURL,
		NotBefore: at.Add(-time.Minute).Unix(), Expires: at.Add(time.Hour).Unix(),
	})
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	if err == nil {
		header.Set("Authorization", "Bearer "+token)
	}
	return header
}
