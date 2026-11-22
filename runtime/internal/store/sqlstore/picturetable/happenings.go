// The happenings, touches and waiting rows of brain.Picture: filing a happening once per tool and source id, and the
// queue of happenings waiting to be filed with its keyset cursor.
package picturetable

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

const longestCause = 500

// File files a happening once per tool and source id in one transaction, finding each thing it touches by any of its
// keys: no thing makes one, one thing changes it, two or more are linked and flagged for a person, never joined.
func (t *Table) File(ctx context.Context, tenant string, h brain.Happening) (brain.Filed, error) {
	for _, touch := range h.Touches {
		if err := t.check(touch); err != nil {
			return brain.Filed{}, err
		}
	}
	var filed brain.Filed
	err := t.d.Tx(ctx, false, func(tx *sql.Tx) error {
		var err error
		filed, err = t.fileIn(ctx, tx, tenant, h)
		return err
	})
	return filed, err
}

func (t *Table) earlier(ctx context.Context, tx *sql.Tx, tenant string, h brain.Happening) (brain.Filed, bool, error) {
	var id string
	err := tx.QueryRowContext(ctx, t.d.Q(`SELECT id FROM brain_happenings
		WHERE tenant = ? AND tool = ? AND source_id = ?`), tenant, h.Tool, h.SourceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return brain.Filed{}, false, nil
	}
	if err != nil {
		return brain.Filed{}, false, failed("looking for a filed happening", err)
	}
	filed := brain.Filed{Happening: id, Duplicate: true, Things: []string{}}
	rows, err := tx.QueryContext(ctx, t.d.Q(`SELECT thing FROM brain_touches
		WHERE tenant = ? AND happening = ? ORDER BY thing`), tenant, id)
	if err != nil {
		return filed, true, failed("reading what a happening touched", err)
	}
	for rows.Next() {
		var thing string
		if err = rows.Scan(&thing); err != nil {
			break
		}
		filed.Things = append(filed.Things, thing)
	}
	return filed, true, failed("reading what a happening touched", closed(rows, err))
}

func (t *Table) fileIn(ctx context.Context, tx *sql.Tx, tenant string, h brain.Happening) (brain.Filed, error) {
	if before, found, err := t.earlier(ctx, tx, tenant, h); found || err != nil {
		if err == nil {
			err = t.unwait(ctx, tx, tenant, h)
		}
		return before, err
	}
	now, when := t.now(), h.At
	if when.IsZero() {
		when = now
	}
	if h.ID == "" {
		h.ID = t.newID()
	}
	filed := brain.Filed{Happening: h.ID, Things: []string{}}
	for _, touch := range h.Touches {
		matches, err := t.find(ctx, tx, tenant, touch)
		if err != nil {
			return filed, err
		}
		id, err := t.settle(ctx, tx, tenant, when, touch, matches, &filed)
		if err != nil {
			return filed, err
		}
		filed.Things = append(filed.Things, id)
	}
	return filed, t.record(ctx, tx, tenant, h, when, now, filed)
}

func (t *Table) unwait(ctx context.Context, tx *sql.Tx, tenant string, h brain.Happening) error {
	_, err := tx.ExecContext(ctx, t.d.Q(`DELETE FROM brain_waiting WHERE tenant = ? AND tool = ? AND source_id = ?`),
		tenant, h.Tool, h.SourceID)
	return failed("clearing a waiting happening", err)
}

func (t *Table) settle(ctx context.Context, tx *sql.Tx, tenant string, when time.Time, touch brain.Touch,
	matches []string, filed *brain.Filed,
) (string, error) {
	if len(matches) == 0 {
		filed.Created++
		id, err := t.create(ctx, tx, tenant, when, touch)
		return id, err
	}
	if len(matches) == 1 {
		return matches[0], t.update(ctx, tx, tenant, matches[0], when, touch)
	}
	for _, other := range matches[1:] {
		linked, err := t.link(ctx, tx, tenant, matches[0], other, nanos(when))
		if err != nil {
			return "", err
		}
		if linked {
			filed.Linked++
			filed.JoinFlags = append(filed.JoinFlags, other)
		}
	}
	return matches[0], nil
}

func (t *Table) record(ctx context.Context, tx *sql.Tx, tenant string, h brain.Happening, when, now time.Time,
	filed brain.Filed,
) error {
	from := h.FromKind
	if from == "" {
		from = brain.FromTool
	}
	var handler any
	if h.Handler != "" {
		handler = h.Handler
	}
	_, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO brain_happenings (tenant, id, tool, source_id, at, from_kind,
		from_name, what, handler, filed, ord) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), tenant, h.ID, h.Tool, h.SourceID,
		nanos(when), from, h.FromName, h.What, handler, nanos(now), nanos(now))
	for _, thing := range filed.Things {
		if err != nil {
			break
		}
		_, err = tx.ExecContext(ctx, t.d.Q(`INSERT INTO brain_touches (tenant, happening, thing) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`), tenant, h.ID, thing)
	}
	if err == nil {
		err = t.unwait(ctx, tx, tenant, h)
	}
	if err == nil && h.Handler == "" {
		kind := ""
		if len(h.Touches) > 0 {
			kind = h.Touches[0].Kind
		}
		_, err = tx.ExecContext(ctx, t.d.Q(`INSERT INTO brain_unhandled (tenant, kind, what, count, last)
			VALUES (?, ?, ?, 1, ?) ON CONFLICT (tenant, kind, what) DO UPDATE SET count = brain_unhandled.count + 1,
			last = excluded.last`), tenant, kind, h.What, nanos(now))
	}
	return failed("recording a happening", err)
}

// Queue keeps happenings waiting to be filed, once per tool and source id, skipping one filed or waiting already, and
// says how many were new.
func (t *Table) Queue(ctx context.Context, tenant string, hs []brain.Happening) (int, error) {
	queued := 0
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		base := nanos(t.now())
		for n, h := range hs {
			done, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO brain_waiting (tenant, tool, source_id, body, queued,
				attempts, error, parked) SELECT ?, ?, ?, ?, CAST(? AS BIGINT), 0, NULL, 0 WHERE NOT EXISTS
				(SELECT 1 FROM brain_happenings WHERE tenant = ? AND tool = ? AND source_id = ?)
				ON CONFLICT DO NOTHING`), tenant, h.Tool, h.SourceID, encode(h), base+int64(n), tenant, h.Tool, h.SourceID)
			if err != nil {
				return failed("queueing a happening", err)
			}
			added, _ := done.RowsAffected()
			queued += int(added)
		}
		return nil
	})
	return queued, err
}

var errBadCursor = errors.New("the cursor is not one the picture gave")

func cursorOf(w waiting) string {
	text := strconv.FormatInt(w.queued, 10) + "\x00" + w.tool + "\x00" + w.source
	return base64.RawURLEncoding.EncodeToString([]byte(text))
}

func readCursor(cursor string) (waiting, error) {
	if cursor == "" {
		return waiting{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	parts := strings.SplitN(string(raw), "\x00", 3)
	if err != nil || len(parts) != 3 {
		return waiting{}, errBadCursor
	}
	queued, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return waiting{}, errBadCursor
	}
	return waiting{queued: queued, tool: parts[1], source: parts[2]}, nil
}

type waiting struct {
	tool, source, body string
	queued             int64
}

func (t *Table) waitingAfter(ctx context.Context, tenant string, after waiting, limit int) ([]waiting, error) {
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT tool, source_id, queued, body FROM brain_waiting
		WHERE tenant = ? AND parked = 0 AND (queued > ? OR (queued = ? AND (tool > ? OR (tool = ? AND source_id > ?))))
		ORDER BY queued, tool, source_id LIMIT ?`), tenant, after.queued, after.queued, after.tool, after.tool,
		after.source, limit)
	if err != nil {
		return nil, failed("taking waiting happenings", err)
	}
	held := []waiting{}
	for rows.Next() {
		var w waiting
		if err = rows.Scan(&w.tool, &w.source, &w.queued, &w.body); err != nil {
			break
		}
		held = append(held, w)
	}
	return held, failed("taking waiting happenings", closed(rows, err))
}

// Take gives one page of the waiting happenings that are not parked, oldest first, and the cursor of the next page,
// empty on the last. A waiting row whose body does not read is parked with that as its error.
func (t *Table) Take(ctx context.Context, tenant, cursor string, limit int) ([]brain.Happening, string, error) {
	after, err := readCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 {
		limit = brain.IntakePage
	}
	held, err := t.waitingAfter(ctx, tenant, after, limit+1)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(held) > limit {
		held, next = held[:limit], cursorOf(held[limit-1])
	}
	page := []brain.Happening{}
	for _, w := range held {
		h, readable := decode(w.body)
		if readable {
			page = append(page, h)
			continue
		}
		bare := brain.Happening{Tool: w.tool, SourceID: w.source}
		if err = t.Park(ctx, tenant, bare, errors.New("its body does not read")); err != nil {
			return nil, "", err
		}
	}
	return page, next, nil
}

// Park keeps a happening that failed to file waiting with its error, out of Take, and counts the attempt.
func (t *Table) Park(ctx context.Context, tenant string, h brain.Happening, cause error) error {
	reason := ""
	if cause != nil {
		reason = cause.Error()
	}
	reason = reason[:min(len(reason), longestCause)]
	_, err := t.d.DB.ExecContext(ctx, t.d.Q(`INSERT INTO brain_waiting (tenant, tool, source_id, body, queued,
		attempts, error, parked) VALUES (?, ?, ?, ?, ?, 1, ?, 1) ON CONFLICT (tenant, tool, source_id)
		DO UPDATE SET parked = 1, attempts = brain_waiting.attempts + 1, error = excluded.error`), tenant, h.Tool,
		h.SourceID, encode(h), nanos(t.now()), reason)
	return failed("parking a happening", err)
}
