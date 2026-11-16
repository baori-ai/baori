package memory

import (
	"cmp"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func (m *Store) rows() []store.RunRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := make([]store.RunRow, 0, len(m.runOrder))
	for at, id := range m.runOrder {
		record := m.runs[id]
		row := store.Summarise(record.run, record.events)
		row.Order = int64(at + 1)
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b store.RunRow) int {
		return cmp.Or(b.Created.Compare(a.Created), cmp.Compare(b.Order, a.Order))
	})
	return rows
}

// SearchRuns gives one page of the matching runs, newest first, after the cursor.
func (m *Store) SearchRuns(q store.RunQuery) (store.RunPage, error) {
	page := store.RunPage{Runs: []store.RunRow{}}
	after := func(store.RunRow) bool { return true }
	if q.Cursor != "" {
		created, order, err := store.ReadCursor(q.Cursor)
		if err != nil {
			return page, err
		}
		after = func(row store.RunRow) bool {
			at := row.Created.UnixNano()
			return at < created || at == created && row.Order < order
		}
	}
	for _, row := range m.rows() {
		if !q.Matches(row) || !after(row) {
			continue
		}
		if len(page.Runs) == q.Size() {
			page.Next = store.CursorOf(page.Runs[len(page.Runs)-1])
			break
		}
		page.Runs = append(page.Runs, row)
	}
	return page, nil
}

// RunCodes counts the runs per error code, most first.
func (m *Store) RunCodes(agents []string) ([]store.CodeCount, error) {
	counts := map[string]int{}
	for _, row := range m.rows() {
		if row.ErrorCode != "" && (store.RunQuery{Agents: agents}).Matches(row) {
			counts[row.ErrorCode]++
		}
	}
	return store.SortCodes(counts), nil
}
