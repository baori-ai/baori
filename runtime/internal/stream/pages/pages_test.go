package pages_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
)

type log struct {
	total  int
	limits []int
}

func (l *log) Events(_ string, from int) ([]events.Event, error) {
	var found []events.Event
	for seq := max(from, 1); seq <= l.total; seq++ {
		found = append(found, events.Event{Seq: seq})
	}
	return found, nil
}

type paged struct{ log }

func (p *paged) EventsPage(runID string, from, limit int) ([]events.Event, error) {
	p.limits = append(p.limits, limit)
	found, _ := p.Events(runID, from)
	return found[:min(limit, len(found))], nil
}

type broken struct{}

func (broken) Events(string, int) ([]events.Event, error) { return nil, errors.New("gone") }

// @obligation AC-80
func TestPagesOf500(t *testing.T) {
	reader := &paged{log{total: 5000}}
	from, read := 0, 0
	for {
		page, err := pages.Read(reader, "r", from)
		if err != nil {
			t.Fatal(err)
		}
		read += len(page)
		if !pages.Full(page) {
			break
		}
		from = page[len(page)-1].Seq + 1
	}
	if read != 5000 || len(reader.limits) != 11 || reader.limits[0] != pages.Size {
		t.Fatalf("read %d events in %d pages %v", read, len(reader.limits), reader.limits)
	}
	whole, _ := pages.Read(&log{total: 700}, "r", 0)
	if len(whole) != pages.Size {
		t.Fatalf("a reader that does not page gave %d events in one page", len(whole))
	}
	if _, err := pages.Read(broken{}, "r", 0); err == nil {
		t.Fatal("a failed read was not returned")
	}
}
