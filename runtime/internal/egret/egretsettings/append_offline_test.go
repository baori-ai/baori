package egretsettings

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

const (
	chainLockText = "pg_advisory_xact_lock"
	headText      = "order by sequence desc"
	rangeText     = "sequence between"
	insertText    = "insert into egret_settings.audit_chain"
	company       = "01m89htrxp29v1q0swgp814fr5"
)

// chainServer is a settings database whose company chain holds head 2 and, in the batch's range, sequence 3.
func chainServer() *server {
	return &server{rules: []rule{
		{match: headText, rows: [][]driver.Value{{int64(2), "h2"}}},
		{match: rangeText, rows: [][]driver.Value{{int64(3), "u3", "h3"}}},
	}}
}

func event(sequence int64, codes ...string) egret.AuditEvent {
	return egret.AuditEvent{
		ULID: "u", Sequence: sequence, RecordedAt: "2026-12-08T10:00:00.000000Z", Code: "agent.installed",
		Codes: codes, PreviousHash: "p", Hash: "h",
	}
}

// @obligation AC-18
// TestAC18OnPostgresABatchIsStoredWholeUnderTheCompanyLock locks the company's chain, hands plan the stored head and
// the events held in the range, and inserts what plan gives in one transaction, codes as a JSON list or null and the
// time exactly as Egret wrote it; Head reads the stored head, and a company with none has a zero head.
func TestAC18OnPostgresABatchIsStoredWholeUnderTheCompanyLock(t *testing.T) {
	s := chainServer()
	var seen Head
	var held map[int64]Stored
	err := s.open().Append(context.Background(), company, 3, 4, func(head Head, stored map[int64]Stored) (
		[]egret.AuditEvent, error,
	) {
		seen, held = head, stored
		return []egret.AuditEvent{event(4, "a.b"), event(5)}, nil
	})
	lock, values, first := s.valuesOf(chainLockText), s.valuesOf(insertText), s.bound[at(s, insertText)]
	if failed(err != nil, seen != (Head{Sequence: 2, Hash: "h2"}), held[3] != (Stored{ULID: "u3", Hash: "h3"}),
		len(s.commands(insertText)) != 2, len(s.commands(commitText)) != 1,
		len(lock) != 1 || lock[0] != "egret_settings.audit_chain:"+company,
		first[12] != `["a.b"]`, values[12] != nil, values[3] != time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("a batch gave %v, head %+v, held %v, lock %v, inserts %v and %v", err, seen, held, lock, first, values)
	}
	head, err := s.open().Head(context.Background(), company)
	empty, emptyErr := (&server{}).open().Head(context.Background(), company)
	if failed(err != nil, head != (Head{Sequence: 2, Hash: "h2"}), emptyErr != nil, empty != (Head{})) {
		t.Fatalf("the heads are %+v (%v) and %+v (%v)", head, err, empty, emptyErr)
	}
}

// @obligation AC-19
// TestAC19OnPostgresEachFailureStoresNothing fails each step of an append in turn: the transaction, the chain lock,
// the head read, the range read, plan, an event time Egret does not write, the insert and the commit. Every one is an
// error and none commits.
func TestAC19OnPostgresEachFailureStoresNothing(t *testing.T) {
	fail := func(match string, rows ...[]driver.Value) *server { return failing(chainServer, match, rows...) }
	broken := chainServer()
	broken.broken = errRefused
	cases := map[string]struct {
		s      *server
		events []egret.AuditEvent
		plan   error
		says   string
	}{
		"BEGIN":                {s: fail(beginText), says: refusedText},
		"the chain lock":       {s: fail(chainLockText), says: refusedText},
		"the head read":        {s: fail(headText), says: refusedText},
		"the range read":       {s: fail(rangeText), says: refusedText},
		"a range row":          {s: fail(rangeText, []driver.Value{"x", "u", "h"}), says: "converting"},
		"broken rows":          {s: broken, says: refusedText},
		"plan":                 {s: chainServer(), plan: errors.New("audit-chain-broken"), says: "audit-chain-broken"},
		"a time Egret refuses": {s: chainServer(), events: []egret.AuditEvent{{Sequence: 4}}, says: "event 4"},
		"the insert":           {s: fail(insertText), events: []egret.AuditEvent{event(4)}, says: refusedText},
		commitText:             {s: fail(commitText), says: refusedText},
	}
	for name, c := range cases {
		err := c.s.open().Append(context.Background(), company, 3, 4, func(Head, map[int64]Stored) (
			[]egret.AuditEvent, error,
		) {
			return c.events, c.plan
		})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s gave %v", name, err)
		}
		if name != commitText && len(c.s.commands(commitText)) != 0 {
			t.Errorf("%s committed", name)
		}
	}
}
