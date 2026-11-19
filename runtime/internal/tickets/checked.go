package tickets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// CheckKept is how long a ticket check stays on the front desk, the longest a far side retries a delivery.
const CheckKept = 72 * time.Hour

// ErrRetryLater marks an answer the guard could not check now; nothing of it was kept, and the sender's own retry
// delivers it later.
var ErrRetryLater = errors.New("the answer could not be checked now; send it again later")

// Checked answers a repeat of a ticket answer from its ticket check on the front desk, without waking the run
// database. A miss asks the host, which reads the run database, and the check is written only after the host kept a
// first answer there, so a lost or expired check costs one read and never a second apply.
type Checked struct {
	Host   Host
	Desk   frontdesk.Desk
	Tenant string
	Now    func() time.Time
}

// check is what a ticket check keeps: the digest of the first answer.
type check struct {
	Digest string `json:"digest"`
}

func digestOf(payload any) string {
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// AnswerTicket answers already received for the same answer and already answered for another on a hit, and asks the
// host on a miss. A desk that cannot be read refuses with a retry-later answer rather than letting the answer through.
func (c Checked) AnswerTicket(ref Ref, payload any) (bool, error) {
	parked := stepplan.ParkedID(ref.RunID, ref.Path, ref.Attempt)
	key := frontdesk.Key{Tenant: c.Tenant, Kind: frontdesk.TicketCheck, Name: parked}
	held, found, err := c.Desk.Get(context.Background(), key)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrRetryLater, err)
	}
	digest := digestOf(payload)
	if found {
		var kept check
		if json.Unmarshal(held.Value, &kept) != nil || kept.Digest != digest {
			return false, ErrAnswered
		}
		return false, nil
	}
	first, err := c.Host.AnswerTicket(ref, payload)
	if err == nil && first {
		value, _ := json.Marshal(check{Digest: digest})
		_, _ = c.Desk.Put(context.Background(), frontdesk.Put{Item: frontdesk.Item{
			Key: key, Value: value, ExpiresAt: c.Now().Add(CheckKept),
		}})
	}
	return first, err
}

// TicketVerdict gives the host's verdict on an answer under a control, and accepts every answer for a host with none.
func (c Checked) TicketVerdict() (seams.Verdict, error) {
	if controlled, ok := c.Host.(Controlled); ok {
		return controlled.TicketVerdict()
	}
	return seams.Verdict{}, nil
}
