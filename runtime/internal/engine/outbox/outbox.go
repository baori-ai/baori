// Package outbox writes a run's outbox messages: one per channel a via names, in channel order.
package outbox

import (
	"maps"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Save writes one message per channel of a via, each a copy of the one given with its channel, its addressee and the
// time it was written, and gives the channels in the order written. Each write that fails is given to failed and the
// rest are still written.
func Save(
	save func(store.Message) error, now func() time.Time, message store.Message, via map[string]any, failed func(error),
) []string {
	channels := slices.Sorted(maps.Keys(via))
	for _, channel := range channels {
		to, _ := via[channel].(string)
		one := message
		one.Channel, one.To, one.Created = channel, to, now()
		if err := save(one); err != nil {
			failed(err)
		}
	}
	return channels
}
