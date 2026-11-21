package framewire

import (
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/linktable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/stepuptable"
)

// Durable is a run database that keeps the gates' step-up challenges and used email links, so every guard replica
// on it redeems a challenge and spends a link once.
type Durable interface {
	Challenges() *stepuptable.Table
	UsedLinks() *linktable.Table
}

// Shared is what a store gives the gates: the challenge and used link stores of a durable run database, or none for
// a store held in memory, whose guard runs alone and keeps both in its own process.
func Shared(held any) (stepup.Store, mailconfirm.Spent) {
	durable, ok := held.(Durable)
	if !ok {
		return nil, nil
	}
	return durable.Challenges(), durable.UsedLinks()
}
