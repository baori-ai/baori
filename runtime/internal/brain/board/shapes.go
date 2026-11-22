package board

import (
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// StateCount is how many things of a kind are in one state.
type StateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

// GroupCount is how many things one group holds; all eight groups are always listed.
type GroupCount struct {
	Group brain.Group `json:"group"`
	Count int         `json:"count"`
}

// KindCount is one kind of thing: its group, how many there are and how many sit in each state.
type KindCount struct {
	Kind   string       `json:"kind"`
	Group  brain.Group  `json:"group"`
	Count  int          `json:"count"`
	States []StateCount `json:"states"`
}

// StuckRow is a held thing waiting past its kind's stuck age: its id, kind, group, state and whole days waiting.
type StuckRow struct {
	ID    string      `json:"id"`
	Kind  string      `json:"kind"`
	Group brain.Group `json:"group"`
	State string      `json:"state"`
	Days  int         `json:"days"`
}

// UnhandledRow is happenings no agent handles, counted by kind and what.
type UnhandledRow struct {
	Kind  string `json:"kind"`
	What  string `json:"what"`
	Count int    `json:"count"`
}

// Board is the See board: measures, problems and the queued happenings. Empty says there is nothing to show yet.
type Board struct {
	Empty     bool           `json:"empty"`
	Groups    []GroupCount   `json:"groups"`
	Kinds     []KindCount    `json:"kinds"`
	Stuck     []StuckRow     `json:"stuck"`
	StuckAll  int            `json:"stuckAll"`
	Unhandled []UnhandledRow `json:"unhandled"`
	JoinFlags int            `json:"joinFlags"`
	Queued    int            `json:"queued"`
}

// Compose lays the measures and problems of one picture out as the board.
func Compose(s brain.Settings, m brain.Measures, stuck []brain.Stuck, unhandled []brain.Unhandled) Board {
	things := 0
	groups := make([]GroupCount, 0, len(brain.Groups()))
	for _, g := range brain.Groups() {
		groups = append(groups, GroupCount{Group: g, Count: m.ByGroup[g]})
		things += m.ByGroup[g]
	}
	return Board{
		Empty:     things == 0 && m.Queued == 0 && m.Unhandled == 0,
		Groups:    groups,
		Kinds:     kindsOf(s, m),
		Stuck:     stuckRows(stuck),
		StuckAll:  len(stuck),
		Unhandled: unhandledRows(unhandled),
		JoinFlags: m.JoinFlags,
		Queued:    m.Queued,
	}
}

func kindsOf(s brain.Settings, m brain.Measures) []KindCount {
	kinds := make([]KindCount, 0, len(m.ByKindState))
	for kind, states := range m.ByKindState {
		one := KindCount{Kind: kind, Group: s.Kinds[kind].Group, States: statesOf(s.Kinds[kind].States, states)}
		for _, n := range states {
			one.Count += n
		}
		kinds = append(kinds, one)
	}
	order := groupOrder()
	sort.Slice(kinds, func(i, j int) bool {
		if order[kinds[i].Group] != order[kinds[j].Group] {
			return order[kinds[i].Group] < order[kinds[j].Group]
		}
		return kinds[i].Kind < kinds[j].Kind
	})
	return kinds
}

func groupOrder() map[brain.Group]int {
	order := map[brain.Group]int{}
	for i, g := range brain.Groups() {
		order[g] = i
	}
	return order
}

func statesOf(listed []string, counts map[string]int) []StateCount {
	out := make([]StateCount, 0, len(counts))
	seen := map[string]bool{}
	for _, state := range listed {
		if n, found := counts[state]; found {
			out = append(out, StateCount{State: state, Count: n})
			seen[state] = true
		}
	}
	var rest []string
	for state := range counts {
		if !seen[state] {
			rest = append(rest, state)
		}
	}
	sort.Strings(rest)
	for _, state := range rest {
		out = append(out, StateCount{State: state, Count: counts[state]})
	}
	return out
}

func stuckRows(stuck []brain.Stuck) []StuckRow {
	rows := make([]StuckRow, 0, len(stuck))
	for _, s := range stuck {
		rows = append(rows, StuckRow{
			ID: s.Thing.ID, Kind: s.Thing.Kind, Group: s.Thing.Group, State: s.Thing.State, Days: s.Days,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Days != rows[j].Days {
			return rows[i].Days > rows[j].Days
		}
		return rows[i].ID < rows[j].ID
	})
	if len(rows) > MaxRows {
		rows = rows[:MaxRows]
	}
	return rows
}

func unhandledRows(unhandled []brain.Unhandled) []UnhandledRow {
	rows := make([]UnhandledRow, 0, len(unhandled))
	for _, u := range unhandled {
		rows = append(rows, UnhandledRow{Kind: u.Kind, What: u.What, Count: u.Count})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].Kind+"\x00"+rows[i].What < rows[j].Kind+"\x00"+rows[j].What
	})
	if len(rows) > MaxRows {
		rows = rows[:MaxRows]
	}
	return rows
}

// KeyRow is one of a thing's keys; a personal key shows no value, only that it is there.
type KeyRow struct {
	Tool     string `json:"tool"`
	Name     string `json:"name"`
	Value    string `json:"value,omitempty"`
	Personal bool   `json:"personal"`
}

// HolderRow is who holds a thing; a person holder is named by role.
type HolderRow struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// ThingRow is one thing as the console lists it.
type ThingRow struct {
	ID        string      `json:"id"`
	Group     brain.Group `json:"group"`
	Kind      string      `json:"kind"`
	Keys      []KeyRow    `json:"keys"`
	State     string      `json:"state"`
	Holder    HolderRow   `json:"holder"`
	Since     time.Time   `json:"since"`
	Next      string      `json:"next,omitempty"`
	Floor     string      `json:"floor,omitempty"`
	DataClass string      `json:"dataClass"`
	Links     []string    `json:"links"`
}

// ThingsPage is one page of things and the cursor of the next, empty on the last.
type ThingsPage struct {
	Things []ThingRow `json:"things"`
	Next   string     `json:"next"`
}

func thingsOf(found []brain.Thing) []ThingRow {
	rows := make([]ThingRow, 0, len(found))
	for _, t := range found {
		keys := make([]KeyRow, 0, len(t.Keys))
		for _, k := range t.Keys {
			row := KeyRow{Tool: k.Tool, Name: k.Name, Personal: k.Personal}
			if !k.Personal {
				row.Value = k.Value
			}
			keys = append(keys, row)
		}
		links := t.Links
		if links == nil {
			links = []string{}
		}
		rows = append(rows, ThingRow{
			ID: t.ID, Group: t.Group, Kind: t.Kind, Keys: keys, State: t.State,
			Holder: HolderRow{Kind: t.Holder.Kind, Name: t.Holder.Name}, Since: t.Since, Next: t.Next,
			Floor: t.Floor, DataClass: t.DataClass, Links: links,
		})
	}
	return rows
}
