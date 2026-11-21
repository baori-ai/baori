// Package pages reads a run's stored events in bounded pages, so a reader resuming from seq 0 on a long run never
// holds the whole history at once: the event stream, the broadcasters and a reconnecting viewer all read through it.
package pages

import "github.com/baori-ai/baori/runtime/internal/events"

// Size is the most events one page holds: a reconnecting viewer replays history in pages of 500.
const Size = 500

// Reader reads a run's events from a seq on, that seq included, in seq order.
type Reader interface {
	Events(runID string, from int) ([]events.Event, error)
}

// Paged is a reader that reads at most a number of events itself, so a page never loads more than it gives.
type Paged interface {
	EventsPage(runID string, from, limit int) ([]events.Event, error)
}

// Read gives at most Size events of a run from a seq on. A reader that reads in pages itself is asked for one page;
// any other is read and held to one page.
func Read(reader Reader, runID string, from int) ([]events.Event, error) {
	if paged, ok := reader.(Paged); ok {
		return paged.EventsPage(runID, from, Size)
	}
	found, err := reader.Events(runID, from)
	if len(found) > Size {
		found = found[:Size]
	}
	return found, err
}

// Full says a page held as many events as a page may, so more may follow at once.
func Full(page []events.Event) bool {
	return len(page) >= Size
}
