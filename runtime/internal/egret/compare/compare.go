// Package compare is the comparison surface of Egret 13.7 (AF-D152): the server says, exactly, how the flows and the
// agent settings of one environment's release differ from what is live in production, and Egret's comparison cannot
// fake it. It compares facts, never code lines, and every row says changed, added or removed in words. It reads the
// releases the road already verified and kept (DirReleases), serves them only through a single-use viewing link of
// purpose compare, and frames the page by BAORI_EGRET_ORIGIN alone, as the names page does. The confirmation window
// and Go live are the golive page, unchanged: this page has no confirm button of its own.
package compare

import (
	"cmp"
	"slices"
	"strings"
)

// The words of a row's change.
const (
	Added   = "added"
	Changed = "changed"
	Removed = "removed"
)

// The states a comparison ends on. Only differs shows rows; the others are one fixed sentence each.
const (
	StateDiffers      = "differs"
	StateSame         = "same"
	StateNoProduction = "no-production"
	StateNoOther      = "no-other"
)

// changeWords say the change in words, so colour is never the only sign.
func changeWords() map[string]string {
	return map[string]string{Added: "Added", Changed: "Changed", Removed: "Removed"}
}

// fact is one thing a release says of an agent: a flow fact or a setting. Its name is exact; its label is the plain
// words the page shows first.
type fact struct {
	agent, name, label, value string
	waiting                   bool
}

// Row is one difference between the two columns. Base is the reference column's value and Next the compared column's.
// An added row has no base value and a removed row no next value; both say so in words.
type Row struct {
	Agent      string `json:"agent"`
	Name       string `json:"name"`
	Label      string `json:"label"`
	Change     string `json:"change"`
	ChangeWord string `json:"change_word"`
	Base       string `json:"base"`
	Next       string `json:"next"`
	Waiting    bool   `json:"waiting,omitempty"`
}

// absent is what a column says of a fact it does not have.
const absent = "Not in this release"

// diff is the exact difference of two sets of facts: a fact only in next is added, one only in base is removed, and
// one in both with another value is changed. A fact the same in both is not a row. Rows are sorted by agent and name.
func diff(base, next []fact) []Row {
	keyOf := func(f fact) string { return f.agent + "\x00" + f.name }
	was := map[string]fact{}
	for _, f := range base {
		was[keyOf(f)] = f
	}
	now := map[string]fact{}
	for _, f := range next {
		now[keyOf(f)] = f
	}
	var rows []Row
	for key, after := range now {
		before, had := was[key]
		switch {
		case !had:
			rows = append(rows, rowOf(after, Added, absent, after.value))
		case before.value != after.value:
			rows = append(rows, rowOf(after, Changed, before.value, after.value))
		}
	}
	for key, before := range was {
		if _, has := now[key]; !has {
			rows = append(rows, rowOf(before, Removed, before.value, absent))
		}
	}
	words := changeWords()
	for i := range rows {
		rows[i].ChangeWord = words[rows[i].Change]
	}
	slices.SortFunc(rows, func(a, b Row) int {
		return cmp.Or(strings.Compare(a.Agent, b.Agent), strings.Compare(a.Name, b.Name),
			strings.Compare(a.Label, b.Label))
	})
	return rows
}

func rowOf(f fact, change, base, next string) Row {
	return Row{
		Agent: f.agent, Name: f.name, Label: f.label, Change: change, Base: base, Next: next, Waiting: f.waiting,
	}
}
