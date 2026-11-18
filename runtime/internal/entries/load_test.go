package entries_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

func TestAC95TheWatcherHearsEveryTableSetSwapsIn(t *testing.T) {
	source := entries.NewSource("")
	source.Set(&entries.Table{})
	var heard []*entries.Table
	source.Watch(func(table *entries.Table) { heard = append(heard, table) })
	first := &entries.Table{Routes: []entries.Route{{Kind: entries.KindSchedule, Address: "hourly UTC"}}}
	second := &entries.Table{}
	source.Set(first)
	source.Set(second)
	if len(heard) != 2 || heard[0] != first || heard[1] != second || source.Table() != second {
		t.Errorf("heard %v, want both tables in the order they were set", heard)
	}
}
