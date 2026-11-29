package bind_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/bind"
)

const (
	messageName = "message"
	subjectKey  = "subject"
	subjectPath = "message.subject"
	startPath   = "start.dateTime"
	endPath     = "end.dateTime"
	proposedAt  = "2026-11-24T10:00:00"
	followUp    = "Follow-up"
	changedText = "changed"
)

func proposal() map[string]any {
	return map[string]any{
		"message": map[string]any{
			"subject":      followUp,
			"toRecipients": []any{map[string]any{"emailAddress": map[string]any{"address": "ana@example.com"}}},
			"body":         map[string]any{"contentType": "text", "content": "Notes"},
		},
		"start": map[string]any{"dateTime": proposedAt, "timeZone": "Europe/Amsterdam"},
	}
}

func digestOf(t *testing.T, value any) string {
	t.Helper()
	digest, err := bind.Digest(value)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	return digest
}

// TestApplySetsOnlyTheNamedLeaves proves AC-4: a change at message.subject and start.dateTime changes those leaves
// only, the proposal is not mutated, and every sibling stays byte-identical.
//
// @obligation AC-4
func TestApplySetsOnlyTheNamedLeaves(t *testing.T) {
	proposed := proposal()
	before := digestOf(t, proposed)
	got := bind.Apply(proposed, map[string]any{subjectPath: "Q3 follow-up, 2 actions", startPath: "2026-11-25T09:00:00"})
	if digestOf(t, proposed) != before {
		t.Fatalf("the proposal changed: %v", proposed)
	}
	if value, _ := bind.At(got, subjectPath); value != "Q3 follow-up, 2 actions" {
		t.Errorf("got subject %v, want the changed subject", value)
	}
	if value, _ := bind.At(got, startPath); value != "2026-11-25T09:00:00" {
		t.Errorf("got start %v, want the changed start", value)
	}
	for _, sibling := range []string{"message.toRecipients", "message.body", "start.timeZone"} {
		want, _ := bind.At(proposed, sibling)
		have, _ := bind.At(got, sibling)
		if digestOf(t, want) != digestOf(t, have) {
			t.Errorf("%s got %v, want it byte-identical to %v", sibling, have, want)
		}
	}
	if _, flat := got[subjectPath]; flat {
		t.Errorf("got a flat %s key, want the leaf set inside message", subjectPath)
	}
}

// TestApplyKeepsALiteralDottedKeyAtTheTop proves AC-4: a literal top-level key with the exact dotted name wins over
// the path and still merges top-level, and a top-level name merges as before.
//
// @obligation AC-4
func TestApplyKeepsALiteralDottedKeyAtTheTop(t *testing.T) {
	proposed := proposal()
	proposed[subjectPath] = "literal"
	got := bind.Apply(proposed, map[string]any{subjectPath: changedText, "note": "added"})
	if got[subjectPath] != changedText || got["note"] != "added" {
		t.Errorf("got %v, want the literal key and the top-level name merged at the top", got)
	}
	if value, _ := bind.At(got, "message.subject"); value != changedText {
		t.Errorf("got %v, want At to read the literal key first", value)
	}
	inner, _ := got["message"].(map[string]any)
	if inner["subject"] != followUp {
		t.Errorf("got nested subject %v, want it untouched", inner["subject"])
	}
}

// TestApplyNeverCreatesABranch proves AC-4: a dotted name the proposal holds no value at never grows an object, and a
// name through a value that is not an object never replaces it.
//
// @obligation AC-4
func TestApplyNeverCreatesABranch(t *testing.T) {
	proposed := proposal()
	got := bind.Apply(proposed, map[string]any{"location.displayName": "Room", "message.subject.x": "deep"})
	if _, grew := got["location"]; grew {
		t.Errorf("got a location branch, want none: %v", got)
	}
	inner, _ := got["message"].(map[string]any)
	if inner["subject"] != followUp {
		t.Errorf("got subject %v, want it untouched", inner["subject"])
	}
	if _, found := bind.At(proposed, "message.subject.x"); found {
		t.Errorf("At found a value under a string, want none")
	}
	if _, found := bind.At(proposed, "mess"); found {
		t.Errorf("At matched a prefix of a key, want whole segments only")
	}
}

// TestCheckNamesTheFullDottedPath proves AC-4: Check passes the rebound input and names the full dotted path of any
// other difference.
//
// @obligation AC-4
func TestCheckNamesTheFullDottedPath(t *testing.T) {
	approved := bind.Apply(proposal(), map[string]any{subjectPath: "Changed"})
	if err := bind.Check(approved, bind.Apply(proposal(), map[string]any{subjectPath: "Changed"})); err != nil {
		t.Fatalf("got %v, want the rebound input to pass", err)
	}
	tampered := bind.Apply(approved, map[string]any{"message.toRecipients": []any{"eve@example.com"}})
	err := bind.Check(approved, tampered)
	if !errors.Is(err, bind.ErrChanged) || !strings.Contains(err.Error(), "message.toRecipients") {
		t.Errorf("got %v, want ErrChanged naming message.toRecipients", err)
	}
}

// TestEndAfterStartComparesThePair proves AC-10: an end equal to or one second before the start is refused, an end
// one second after is admitted, and text that is no strict date-time is never in order.
//
// @obligation AC-10
func TestEndAfterStartComparesThePair(t *testing.T) {
	cases := []struct {
		name, end string
		want      bool
	}{
		{"equal", proposedAt, false},
		{"one second before", "2026-11-24T09:59:59", false},
		{"one second after", "2026-11-24T10:00:01", true},
		{"with a fraction", "2026-11-24T10:00:00.5", true},
		{"with an offset", "2026-11-24T11:00:00+00:00", true},
		{"not a date-time", "tomorrow at 11", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bind.EndAfterStart(proposedAt, tc.end); got != tc.want {
				t.Errorf("got %v, want %v for end %s", got, tc.want, tc.end)
			}
		})
	}
	for _, bad := range []any{"2026-11-24", "24/11/2026 10:00", 1700000000.0, []any{proposedAt}, nil} {
		if bind.IsTime(bad) {
			t.Errorf("IsTime(%v) said true, want false", bad)
		}
	}
	start, end, paired := bind.TimePair(map[string]string{startPath: bind.KindStart, endPath: bind.KindEnd})
	if start != startPath || end != endPath || !paired {
		t.Errorf("got %s %s %v, want the start and end names paired", start, end, paired)
	}
}

func TestOverlapFindsAParentAndItsChild(t *testing.T) {
	parent, child, found := bind.Overlap([]string{subjectPath, subjectKey, messageName})
	if !found || parent != messageName || child != subjectPath {
		t.Fatalf("Overlap = %q, %q, %v; want message, %s, true", parent, child, found, subjectPath)
	}
	for _, names := range [][]string{
		{subjectPath, "message.body", "start.dateTime"},
		{messageName, "messages.subject"},
		{"start.dateTime", "start.date"},
		nil,
	} {
		if _, _, found := bind.Overlap(names); found {
			t.Errorf("Overlap(%v) found a pair, want none", names)
		}
	}
}

// A change holding a parent and its child gives one result whatever the map order and never panics, whether the parent
// is set to text, which leaves no object for the child, or to an object, which the child is then laid into.
func TestApplyWithAParentAndItsChildIsStable(t *testing.T) {
	for _, parent := range []any{changedText, map[string]any{subjectKey: "inner", "body": "kept"}} {
		var first map[string]any
		for range 50 {
			got := bind.Apply(proposal(), map[string]any{messageName: parent, subjectPath: followUp + " 2"})
			if first == nil {
				first = got
				continue
			}
			if !mapsEqual(first, got) {
				t.Fatalf("Apply gave %v then %v", first, got)
			}
		}
		if message, isObject := first[messageName].(map[string]any); isObject && message[subjectKey] != followUp+" 2" {
			t.Errorf("the child was not laid into the parent object: %v", message)
		}
		if text, isText := first[messageName].(string); isText && text != changedText {
			t.Errorf("message = %q, want %q", text, changedText)
		}
	}
}

func mapsEqual(a, b map[string]any) bool {
	left, errA := bind.Digest(a)
	right, errB := bind.Digest(b)
	return errA == nil && errB == nil && left == right
}
