package memory

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// SaveCard records a card, or replaces the record of the same approval, connection and revision.
func (m *Store) SaveCard(card store.Card) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	saved := card
	saved.Nudged = slices.Clone(card.Nudged)
	cards := m.cards[card.ApprovalID]
	at := slices.IndexFunc(cards, func(c store.Card) bool {
		return c.Connection == card.Connection && c.Revision == card.Revision
	})
	if at < 0 {
		m.cards[card.ApprovalID] = append(cards, saved)
		return nil
	}
	cards[at] = saved
	return nil
}

// Cards lists the cards of an approval, oldest first.
func (m *Store) Cards(approvalID string) ([]store.Card, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cards := slices.Clone(m.cards[approvalID])
	for i := range cards {
		cards[i].Nudged = slices.Clone(cards[i].Nudged)
	}
	return cards, nil
}
