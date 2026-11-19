package frontdesk

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// CardTTL is how long a run status card lives. A run that waits longer reads from the run database again, which wins
// on any disagreement anyway.
const CardTTL = time.Hour

// Card is a run status card: a copy of one run's status, taken from the run database after it was written there. It
// holds no input, result or person, only the status.
type Card struct {
	RunID  string `json:"runId"`
	Status string `json:"status"`
}

// Cards writes and reads the run status cards of one tenant on a desk. A nil Cards writes and reads nothing.
type Cards struct {
	Desk   Desk
	Tenant string
	Now    func() time.Time
	Logger *slog.Logger
}

// CardKey names the status card of a run.
func (c *Cards) CardKey(runID string) Key {
	return Key{Tenant: c.Tenant, Kind: StatusCard, Name: runID}
}

// CopyKey names the approval copy of a run.
func (c *Cards) CopyKey(runID string) Key {
	return Key{Tenant: c.Tenant, Kind: ApprovalCopy, Name: runID}
}

// Status reads a run's status from its card; false when there is no live card or the desk cannot be read, so the
// caller reads the run database.
func (c *Cards) Status(runID string) (string, bool) {
	if c == nil {
		return "", false
	}
	held, found, err := c.Desk.Get(context.Background(), c.CardKey(runID))
	if err != nil || !found {
		return "", false
	}
	var card Card
	if json.Unmarshal(held.Value, &card) != nil || card.RunID != runID {
		return "", false
	}
	return card.Status, true
}

// write copies the run's status onto its card after the run database kept it, only when the status changed. A card
// is a replaceable copy, so a desk that cannot take it is logged and the run goes on; the old card is removed, so
// readers fall back to the run database rather than read a stale status until it expires.
func (c *Cards) write(run store.Run) {
	if status, found := c.Status(run.ID); found && status == run.Status {
		return
	}
	value, _ := json.Marshal(Card{RunID: run.ID, Status: run.Status})
	_, err := c.Desk.Put(context.Background(), Put{Item: Item{
		Key: c.CardKey(run.ID), Value: value, ExpiresAt: c.Now().Add(CardTTL),
	}})
	if err != nil {
		c.logged("writing the run status card", run.ID, err)
		c.logged("removing a run status card that could not be written", run.ID,
			c.Desk.Delete(context.Background(), c.CardKey(run.ID)))
	}
}

// erase removes the run's front desk items that could hold a person: its status card and its approval copy.
func (c *Cards) erase(runID string) {
	for _, key := range []Key{c.CardKey(runID), c.CopyKey(runID)} {
		c.logged("erasing a front desk item", runID, c.Desk.Delete(context.Background(), key))
	}
}

func (c *Cards) logged(what, runID string, err error) {
	if err != nil && c.Logger != nil {
		c.Logger.Warn(what, "run", runID, "error", err)
	}
}

// Wrap gives the store with each run write copied onto the run's card after the run database kept it, each erasure
// reaching the run's front desk items, and its repeat keys and rate limits kept on the desk. A nil Cards gives the
// store as it is.
func (c *Cards) Wrap(held store.Store) store.Store {
	if c == nil {
		return held
	}
	return carded{Store: moved{Store: held, desk: c.Desk, tenant: c.Tenant}, cards: c}
}

type carded struct {
	store.Store
	cards *Cards
}

// CreateRun records the run, then copies its status onto its card.
func (k carded) CreateRun(run store.Run) error {
	if err := k.Store.CreateRun(run); err != nil {
		return err
	}
	k.cards.write(run)
	return nil
}

// UpdateRun records the run, then copies a changed status onto its card.
func (k carded) UpdateRun(run store.Run) error {
	if err := k.Store.UpdateRun(run); err != nil {
		return err
	}
	k.cards.write(run)
	return nil
}

// RunStatus reads a run's status from its card, as Cards.Status does, so a caller holding the store finds the cards.
func (k carded) RunStatus(runID string) (string, bool) {
	return k.cards.Status(runID)
}

// EraseContent erases the run's content, then its front desk items.
func (k carded) EraseContent(runID string) error {
	if err := k.Store.EraseContent(runID); err != nil {
		return err
	}
	k.cards.erase(runID)
	return nil
}

// MoveIn moves a note in: it reads the note, keeps it in the run database through keep, and only then removes it
// from the desk, so the desk is never its only copy for longer than the move. A note that is gone moves nothing.
func MoveIn(ctx context.Context, desk Desk, key Key, keep func(Item) error) (bool, error) {
	note, found, err := desk.Get(ctx, key)
	if err != nil || !found {
		return false, err
	}
	if err := keep(note); err != nil {
		return false, err
	}
	return true, desk.Delete(ctx, key)
}
