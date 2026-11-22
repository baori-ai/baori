package board_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/board"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
)

const boardPath = "/api/brain/board"

// TestTheBoardCountsByGroupKindAndState proves the measures half of AC-105 on the data side.
func TestTheBoardCountsByGroupKindAndState(t *testing.T) {
	got := decode[board.Board](t, serve(t, filled(t), noon(), boardPath))
	if got.Empty || len(got.Groups) != 8 || got.Groups[2].Group != brain.GroupCustomers || got.Groups[2].Count != 1 {
		t.Fatalf("the groups were %+v", got.Groups)
	}
	if got.Groups[4].Group != brain.GroupMoney || got.Groups[4].Count != 2 {
		t.Fatalf("money was %+v", got.Groups[4])
	}
	if len(got.Kinds) != 2 || got.Kinds[0].Kind != signup || got.Kinds[1].Kind != invoice {
		t.Fatalf("the kinds were %+v", got.Kinds)
	}
}

func TestEachKindListsItsStatesInTheOrderOfItsSettings(t *testing.T) {
	got := decode[board.Board](t, serve(t, filled(t), noon(), boardPath))
	if s := got.Kinds[1].States; got.Kinds[1].Count != 2 || len(s) != 2 || s[0].State != "open" || s[1].State != paid {
		t.Fatalf("the states follow the kind's own order, got %+v", s)
	}
}

// TestTheBoardListsStuckThingsWithAgeAndUnhandledHappenings proves the problems half of AC-105 on the data side.
func TestTheBoardListsStuckThingsWithAgeAndUnhandledHappenings(t *testing.T) {
	later := noon().Add(8*24*time.Hour + time.Hour)
	got := decode[board.Board](t, serve(t, filled(t), later, boardPath))
	if got.StuckAll != 2 || len(got.Stuck) != 2 || got.Stuck[0].Days != 8 || got.Stuck[0].ID > got.Stuck[1].ID {
		t.Fatalf("the stuck rows were %+v", got.Stuck)
	}
	if got.Stuck[0].Kind == "" || got.Stuck[0].Group == "" {
		t.Fatalf("a stuck row carries its kind and group: %+v", got.Stuck[0])
	}
	if len(got.Unhandled) != 1 || got.Unhandled[0].Kind != invoice || got.Unhandled[0].Count != 1 {
		t.Fatalf("the unhandled rows were %+v", got.Unhandled)
	}
}

// TestTheEmptyPictureShowsItsEmptyState proves the empty state of AC-105 on the data side.
func TestTheEmptyPictureShowsItsEmptyState(t *testing.T) {
	p := braintest.NewPicture(braintest.Settings())
	empty := decode[board.Board](t, serve(t, p, noon(), boardPath))
	if !empty.Empty || empty.Queued != 0 || len(empty.Groups) != 8 || empty.Stuck == nil || empty.Unhandled == nil {
		t.Fatalf("the empty picture was %+v", empty)
	}
}

// TestAQueuedHappeningShowsAsQueuedUntilIntakeFilesIt proves the queued part of AC-105 on the data side.
func TestAQueuedHappeningShowsAsQueuedUntilIntakeFilesIt(t *testing.T) {
	p := braintest.NewPicture(braintest.Settings())
	queued := happening(shape{stripe, "evt_q", signup, fresh, intake, nil},
		brain.Key{Tool: stripe, Name: "customer", Value: "cus_q"})
	if _, err := p.Queue(context.Background(), "acme", []brain.Happening{queued}); err != nil {
		t.Fatal(err)
	}
	waiting := decode[board.Board](t, serve(t, p, noon(), boardPath))
	if waiting.Empty || waiting.Queued != 1 {
		t.Fatalf("a queued happening was %+v", waiting)
	}
	if _, err := p.File(context.Background(), "acme", queued); err != nil {
		t.Fatal(err)
	}
	filed := decode[board.Board](t, serve(t, p, noon(), boardPath))
	if filed.Queued != 0 || filed.Groups[2].Count != 1 {
		t.Fatalf("a filed happening was %+v", filed)
	}
}

// TestJoinFlagsShowOnTheBoard proves the join flag part of AC-105 on the data side.
func TestJoinFlagsShowOnTheBoard(t *testing.T) {
	p := braintest.NewPicture(braintest.Settings())
	for _, id := range []string{"a", "b"} {
		_, _ = p.File(context.Background(), "acme", happening(shape{"t", id, signup, fresh, intake, nil},
			brain.Key{Tool: "t", Name: "k", Value: id}))
	}
	_, _ = p.File(context.Background(), "acme", happening(shape{"t", "both", signup, fresh, intake, nil},
		brain.Key{Tool: "t", Name: "k", Value: "a"}, brain.Key{Tool: "t", Name: "k", Value: "b"}))
	joined := decode[board.Board](t, serve(t, p, noon(), boardPath))
	if joined.JoinFlags != 2 {
		t.Fatalf("join flags were %d", joined.JoinFlags)
	}
}

func TestTheBoardCapsItsRowsAndKeepsTheCountWhole(t *testing.T) {
	p := braintest.NewPicture(braintest.Settings())
	agent := &brain.Holder{Kind: brain.HolderAgent, Name: "a"}
	for i := 0; i < board.MaxRows+5; i++ {
		id := string(rune('a'+i%26)) + string(rune('a'+i/26))
		_, _ = p.File(context.Background(), "acme",
			happening(shape{"t", id, signup, fresh, "", agent}, brain.Key{Tool: "t", Name: "k", Value: id}))
	}
	got := decode[board.Board](t, serve(t, p, noon().Add(30*24*time.Hour), boardPath))
	if len(got.Stuck) != board.MaxRows || got.StuckAll != board.MaxRows+5 {
		t.Fatalf("stuck rows %d of %d", len(got.Stuck), got.StuckAll)
	}
}

func TestUnhandledRowsAreCappedAndRankedByCount(t *testing.T) {
	rows := make([]brain.Unhandled, 0, board.MaxRows+3)
	for i := 0; i < board.MaxRows+3; i++ {
		what := string(rune('a'+i%26)) + string(rune('a'+i/26))
		rows = append(rows, brain.Unhandled{Kind: "k", What: what, Count: 1})
	}
	rows = append(rows, brain.Unhandled{Kind: "k", What: "z", Count: 9})
	got := board.Compose(braintest.Settings(), brain.Measures{}, nil, rows)
	if len(got.Unhandled) != board.MaxRows || got.Unhandled[0].Count != 9 || got.Unhandled[1].What != "aa" {
		t.Fatalf("the unhandled rows were %+v", got.Unhandled[:2])
	}
}

func TestAStateTheKindDoesNotListStillShowsAfterTheListedOnes(t *testing.T) {
	m := brain.Measures{ByGroup: map[brain.Group]int{}, ByKindState: map[string]map[string]int{
		signup: {"zzz": 1, "active": 2, "aaa": 3},
	}}
	got := board.Compose(braintest.Settings(), m, nil, nil)
	want := []string{"active", "aaa", "zzz"}
	for i, s := range got.Kinds[0].States {
		if s.State != want[i] {
			t.Fatalf("the states were %+v", got.Kinds[0].States)
		}
	}
}

func TestTheThingsListFiltersAndHidesPersonalKeyValues(t *testing.T) {
	all := decode[board.ThingsPage](t, serve(t, filled(t), noon(), "/api/brain/things"))
	if len(all.Things) != 3 || all.Next != "" {
		t.Fatalf("things were %+v", all)
	}
	filter := "/api/brain/things?group=money&kind=invoice&state=paid"
	money := decode[board.ThingsPage](t, serve(t, filled(t), noon(), filter))
	if len(money.Things) != 1 || money.Things[0].State != paid || money.Things[0].Links == nil {
		t.Fatalf("filtered things were %+v", money)
	}
	body := serve(t, filled(t), noon(), "/api/brain/things").Body.String()
	hidden := !strings.Contains(body, "digest-1") && strings.Contains(body, `"personal":true`)
	if !hidden || !strings.Contains(body, "cus_1") {
		t.Fatalf("personal values must be hidden and other values shown: %s", body)
	}
}

func TestTheThingsListRefusesAnUnknownGroup(t *testing.T) {
	w := serve(t, filled(t), noon(), "/api/brain/things?group=dreams")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "eight") {
		t.Fatalf("an unknown group gave %d %s", w.Code, w.Body)
	}
}

func TestAPictureThatCannotBeReadGivesOneSentenceAndNoDetail(t *testing.T) {
	for _, b := range []broken{{measures: true}, {stuck: true}, {unhandled: true}} {
		b.Picture = filled(t)
		w := serve(t, b, noon(), boardPath)
		if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret-detail") ||
			!strings.Contains(w.Body.String(), "could not be read") {
			t.Fatalf("a failing picture gave %d %s", w.Code, w.Body)
		}
	}
	w := serve(t, broken{Picture: filled(t), things: true}, noon(), "/api/brain/things")
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret-detail") {
		t.Fatalf("failing things gave %d %s", w.Code, w.Body)
	}
}

func TestTheBoardOnlyReads(t *testing.T) {
	for _, pattern := range board.Patterns() {
		path := strings.TrimPrefix(pattern, "GET ")
		w := call(t, filled(t), noon(), http.MethodPost, path)
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s gave %d, and the board must only be read", path, w.Code)
		}
	}
}
