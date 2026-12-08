// Package mailconfirm serves the confirm page an approval email links to. The link carries a sealed, expiring token
// bound to one approval and one addressee. Opening it (GET or HEAD, as mail scanners and link previews do) only shows
// the page; the answer is a separate POST that spends the link once. A high-risk approval is never answered from the
// page: Approve leads to the full page and a fresh confirmation through stepup.Challenge.
package mailconfirm

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
)

// KeySize is the length of the key links are sealed with: an AES-256 key.
const KeySize = 32

// ErrKey refuses a link key that is not KeySize bytes long.
var ErrKey = errors.New("the link key must be 32 bytes")

// ErrLink refuses a token that was not sealed with this key, or that cannot be read.
var ErrLink = errors.New("this is not an approval link of this runtime")

// Link is what one approval email link is bound to: its own id, the approval and its run, the approver the email was
// sent to, the signed-in person that approver confirms as, the approval's title, whether it is high risk, the revision
// of the values the email showed, and when the link expires. The token is sealed, so the title travels inside it and is
// never readable in the mail. An answer from the link names Revision, so values changed since the email are refused.
type Link struct {
	ID       string    `json:"i"`
	Approval string    `json:"a"`
	Run      string    `json:"r"`
	To       string    `json:"t"`
	Person   string    `json:"p,omitempty"`
	Title    string    `json:"n"`
	High     bool      `json:"h,omitempty"`
	Revision int       `json:"v"`
	Expires  time.Time `json:"e"`
}

// Addressee is the person a link must be opened by: the signed-in person when the link names one, else the approver.
func (l Link) Addressee() string {
	if l.Person != "" {
		return l.Person
	}
	return l.To
}

// LinkKeyID is the key id a link token names. It is a label, never derived from the key.
const LinkKeyID cryptojob.KeyID = "s1:link"

// Links seals and opens link tokens with one key through the sealing job. A token starts with the published tag
// naming its cipher and key id. A token sealed before the tag still opens as legacy while the crypto suite accepts it.
type Links struct {
	ring *sealing.Ring
}

// NewLinks returns the sealer of one key.
func NewLinks(key []byte) (*Links, error) {
	if len(key) != KeySize {
		return nil, ErrKey
	}
	k, err := sealing.NewKey(LinkKeyID, key)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKey, err)
	}
	return &Links{ring: sealing.NewRing(k)}, nil
}

// Seal writes a link as an opaque token, giving the link a fresh id when it has none.
func (s *Links) Seal(link Link) (string, error) {
	if link.ID == "" {
		link.ID = randomHex(16)
	}
	plain, err := json.Marshal(link)
	if err != nil {
		return "", fmt.Errorf("sealing a link: %w", err)
	}
	sealed, err := sealing.Seal(s.ring, time.Now(), plain, nil)
	if err != nil {
		return "", fmt.Errorf("sealing a link: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open reads a token this key sealed, or refuses it with ErrLink.
func (s *Links) Open(token string) (Link, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return Link{}, ErrLink
	}
	plain, _, err := sealing.Open(time.Now(), raw, nil, s.ring)
	if err != nil {
		return Link{}, ErrLink
	}
	var link Link
	if json.Unmarshal(plain, &link) != nil || link.ID == "" || link.Approval == "" {
		return Link{}, ErrLink
	}
	return link, nil
}

func randomHex(size int) string {
	buffer := make([]byte, size)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

// Spent keeps the links already used. Spend marks a link used until its expiry in one step and says false when it
// already was, so two submits racing each other let exactly one through.
type Spent interface {
	Spend(ctx context.Context, linkID string, until time.Time) (bool, error)
	Used(ctx context.Context, linkID string) (bool, error)
}

// MemorySpent is a Spent held in memory, forgetting each link once its expiry has passed.
type MemorySpent struct {
	mu    sync.Mutex
	until map[string]time.Time
	clock Clock
}

// NewMemorySpent returns an empty MemorySpent reading the clock to forget expired links.
func NewMemorySpent(clock Clock) *MemorySpent {
	return &MemorySpent{until: map[string]time.Time{}, clock: clock}
}

// Spend marks a link used and says whether this was the first time.
func (m *MemorySpent) Spend(_ context.Context, linkID string, until time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock.Now()
	for id, end := range m.until {
		if !now.Before(end) {
			delete(m.until, id)
		}
	}
	if _, used := m.until[linkID]; used {
		return false, nil
	}
	m.until[linkID] = until
	return true, nil
}

// Used says whether a link was spent.
func (m *MemorySpent) Used(_ context.Context, linkID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, used := m.until[linkID]
	return used, nil
}
