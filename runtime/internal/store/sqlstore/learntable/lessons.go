package learntable

// The lessons and refused fingerprints of learning.LessonStore over learning_lessons and learning_refused. The weekly
// numbers and scan cursors that complete the interface are in numbers.go. One open proposal per fingerprint is held
// by the learning_lessons_open index and checked first here, so a refusal names the twin and not the index.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

type resultJSON struct {
	Run    string          `json:"run"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
	Passed bool            `json:"passed"`
}

type proofJSON struct {
	Passed   bool         `json:"passed"`
	Exposing []resultJSON `json:"exposing"`
	Kept     []resultJSON `json:"kept"`
	Diff     string       `json:"diff"`
}

func resultsOut(results []learning.CaseResult) []resultJSON {
	out := make([]resultJSON, 0, len(results))
	for _, r := range results {
		out = append(out, resultJSON{Run: r.Run, Before: r.Before, After: r.After, Passed: r.Passed})
	}
	return out
}

func resultsIn(results []resultJSON) []learning.CaseResult {
	in := make([]learning.CaseResult, 0, len(results))
	for _, r := range results {
		in = append(in, learning.CaseResult{Run: r.Run, Before: r.Before, After: r.After, Passed: r.Passed})
	}
	return in
}

// Lessons is learning.LessonStore over one SQL store.
type Lessons struct {
	d Dialect
}

var _ learning.LessonStore = (*Lessons)(nil)

// NewLessons gives the lesson store over a store's tables.
func NewLessons(d Dialect) *Lessons {
	return &Lessons{d: d}
}

// confidenceScale rounds a confidence read back to six places, because Postgres keeps REAL in single precision.
const confidenceScale = 1e6

func lessonNanos(at time.Time) int64 { return at.UnixNano() }

func lessonMoment(nanos int64) time.Time { return time.Unix(0, nanos).UTC() }

func openList() string {
	quoted := make([]string, 0, len(OpenStates()))
	for _, state := range OpenStates() {
		quoted = append(quoted, "'"+state+"'")
	}
	return strings.Join(quoted, ", ")
}

func isOpen(state learning.State) bool {
	for _, open := range OpenStates() {
		if string(state) == open {
			return true
		}
	}
	return false
}

func (s *Lessons) twin(ctx context.Context, tx *sql.Tx, tenant, id, fingerprint string) error {
	var held string
	err := tx.QueryRowContext(ctx, s.d.Q(`SELECT id FROM learning_lessons WHERE tenant = ? AND fingerprint = ?
		AND id <> ? AND state IN (`+openList()+`)`), tenant, fingerprint, id).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("looking for an open proposal of the lesson: %w", err)
	}
	return fmt.Errorf("%w: fingerprint %s is open in %s", learning.ErrOpenProposal, fingerprint, held)
}

const lessonColumns = `id, agent, agent_version, kind, path, text, target, evidence, expects, confidence, fingerprint,
	state, approval, run, proof, created, updated`

const lessonUpsert = `INSERT INTO learning_lessons (tenant, id, agent, agent_version, kind, path, text, target,
	evidence, expects, confidence, fingerprint, state, approval, run, proof, created, updated)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (tenant, id) DO UPDATE SET agent = excluded.agent, agent_version = excluded.agent_version,
	kind = excluded.kind, path = excluded.path, text = excluded.text, target = excluded.target,
	evidence = excluded.evidence, expects = excluded.expects, confidence = excluded.confidence,
	fingerprint = excluded.fingerprint, state = excluded.state, approval = excluded.approval, run = excluded.run,
	proof = excluded.proof, created = excluded.created, updated = excluded.updated`

func lessonText(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// Save keeps a lesson by its id; a second lesson of an open fingerprint is ErrOpenProposal.
func (s *Lessons) Save(ctx context.Context, tenant string, l learning.Lesson) error {
	evidence, err := json.Marshal(l.Evidence)
	if err != nil {
		return fmt.Errorf("writing the evidence of lesson %s: %w", l.ID, err)
	}
	var proof any
	if l.Proof != nil {
		held, err := json.Marshal(proofJSON{
			Passed: l.Proof.Passed, Exposing: resultsOut(l.Proof.Exposing),
			Kept: resultsOut(l.Proof.Kept), Diff: l.Proof.Diff,
		})
		if err != nil {
			return fmt.Errorf("writing the proof of lesson %s: %w", l.ID, err)
		}
		proof = string(held)
	}
	return s.d.Tx(ctx, true, func(tx *sql.Tx) error {
		if isOpen(l.State) {
			if err := s.twin(ctx, tx, tenant, l.ID, l.Fingerprint); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, s.d.Q(lessonUpsert), tenant, l.ID, l.Agent, l.AgentVersion, string(l.Kind),
			string(l.Path), l.Text, l.Target, string(evidence), string(l.Expects), l.Confidence, l.Fingerprint,
			string(l.State), lessonText(l.Approval), lessonText(l.Run), proof, lessonNanos(l.Created), lessonNanos(l.Updated))
		if err != nil {
			return fmt.Errorf("keeping lesson %s: %w", l.ID, err)
		}
		return nil
	})
}

type lessonRow interface{ Scan(...any) error }

func readLesson(row lessonRow) (learning.Lesson, error) {
	var l learning.Lesson
	var kind, path, expects, state, evidence string
	var approval, run, proof sql.NullString
	var created, updated int64
	err := row.Scan(&l.ID, &l.Agent, &l.AgentVersion, &kind, &path, &l.Text, &l.Target, &evidence, &expects, &l.Confidence,
		&l.Fingerprint, &state, &approval, &run, &proof, &created, &updated)
	if err != nil {
		return l, err
	}
	l.Confidence = math.Round(l.Confidence*confidenceScale) / confidenceScale
	l.Kind, l.Path, l.Expects, l.State = learning.Kind(kind), learning.Path(path),
		learning.Measure(expects), learning.State(state)
	l.Approval, l.Run, l.Created, l.Updated = approval.String, run.String, lessonMoment(created), lessonMoment(updated)
	if err := json.Unmarshal([]byte(evidence), &l.Evidence); err != nil {
		return l, fmt.Errorf("reading the evidence of lesson %s: %w", l.ID, err)
	}
	if proof.Valid {
		var held proofJSON
		if err := json.Unmarshal([]byte(proof.String), &held); err != nil {
			return l, fmt.Errorf("reading the proof of lesson %s: %w", l.ID, err)
		}
		l.Proof = &learning.Proof{
			Passed: held.Passed, Exposing: resultsIn(held.Exposing), Kept: resultsIn(held.Kept),
			Diff: held.Diff,
		}
	}
	return l, nil
}

// Lesson gives a lesson by id.
func (s *Lessons) Lesson(ctx context.Context, tenant, id string) (learning.Lesson, bool, error) {
	row := s.d.DB.QueryRowContext(ctx, s.d.Q(`SELECT `+lessonColumns+` FROM learning_lessons
		WHERE tenant = ? AND id = ?`), tenant, id)
	l, err := readLesson(row)
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Lesson{}, false, nil
	}
	return l, err == nil, err
}

// Open gives an agent's lessons whose proposal is still open, oldest first.
func (s *Lessons) Open(ctx context.Context, tenant, agent string) ([]learning.Lesson, error) {
	rows, err := s.d.DB.QueryContext(ctx, s.d.Q(`SELECT `+lessonColumns+` FROM learning_lessons
		WHERE tenant = ? AND agent = ? AND state IN (`+openList()+`) ORDER BY created, id`), tenant, agent)
	if err != nil {
		return nil, fmt.Errorf("listing the open lessons of %s: %w", agent, err)
	}
	return readLessons(rows)
}

// SetState moves a lesson from one state to another only while it is in from, and says whether it moved.
func (s *Lessons) SetState(ctx context.Context, tenant, id string, from, to learning.State) (bool, error) {
	moved := false
	err := s.d.Tx(ctx, true, func(tx *sql.Tx) error {
		var fingerprint, state string
		err := tx.QueryRowContext(ctx, s.d.Q(`SELECT fingerprint, state FROM learning_lessons WHERE tenant = ? AND id = ?`),
			tenant, id).Scan(&fingerprint, &state)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && learning.State(state) != from) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the state of lesson %s: %w", id, err)
		}
		if isOpen(to) {
			if err := s.twin(ctx, tx, tenant, id, fingerprint); err != nil {
				return err
			}
		}
		result, err := tx.ExecContext(ctx, s.d.Q(`UPDATE learning_lessons SET state = ? WHERE tenant = ? AND id = ?
			AND state = ?`), string(to), tenant, id, string(from))
		if err != nil {
			return fmt.Errorf("moving lesson %s to %s: %w", id, to, err)
		}
		changed, err := result.RowsAffected()
		moved = err == nil && changed > 0
		return err
	})
	return moved, err
}

// Refused says whether a person refused a lesson of this fingerprint.
func (s *Lessons) Refused(ctx context.Context, tenant, fingerprint string) (bool, error) {
	var held int
	err := s.d.DB.QueryRowContext(ctx, s.d.Q(`SELECT COUNT(*) FROM learning_refused WHERE tenant = ? AND fingerprint = ?`),
		tenant, fingerprint).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("reading the refused fingerprints: %w", err)
	}
	return held > 0, nil
}

// Refuse keeps a refusal by its fingerprint, so the lesson is never proposed again.
func (s *Lessons) Refuse(ctx context.Context, tenant string, r learning.Refusal) error {
	return s.d.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, s.d.Q(`INSERT INTO learning_refused (tenant, fingerprint, lesson, agent, reason, at)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (tenant, fingerprint, lesson) DO UPDATE SET agent = excluded.agent,
			reason = excluded.reason, at = excluded.at`), tenant, r.Fingerprint, r.Lesson, r.Agent, r.Reason, lessonNanos(r.At))
		if err != nil {
			return fmt.Errorf("keeping the refusal of lesson %s: %w", r.Lesson, err)
		}
		return nil
	})
}

// readLessons reads every row of a lesson query and closes the rows.
func readLessons(rows *sql.Rows) ([]learning.Lesson, error) {
	defer func() { _ = rows.Close() }()
	open := []learning.Lesson{}
	for rows.Next() {
		l, err := readLesson(rows)
		if err != nil {
			return nil, err
		}
		open = append(open, l)
	}
	return open, rows.Err()
}
