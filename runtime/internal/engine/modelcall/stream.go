package modelcall

import (
	"strings"
	"sync"
	"time"
)

// mergeEvery is how long the text of a stream gathers before it is sent on as one model.text.
const mergeEvery = 100 * time.Millisecond

// merger gathers the pieces of one attempt's streamed text and hands them to the host about every mergeEvery, each
// under the next sequence number. The first piece goes at once, so the first words show without a wait.
type merger struct {
	mu   sync.Mutex
	host Host
	id   string
	seq  int
	held strings.Builder
	last time.Time
}

func (m *merger) add(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held.WriteString(text)
	if now := m.host.Now(); m.last.IsZero() || now.Sub(m.last) >= mergeEvery {
		m.flushLocked(now)
	}
}

// flush sends what is held, once the call has ended.
func (m *merger) flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flushLocked(m.host.Now())
}

func (m *merger) flushLocked(now time.Time) {
	if m.held.Len() == 0 {
		return
	}
	m.seq++
	m.host.Text(m.id, m.seq, m.held.String())
	m.held.Reset()
	m.last = now
}
