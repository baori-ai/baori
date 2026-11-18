package fence_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/fence"
)

func TestTheFirstSiblingToEndAGroupIsTheOneItsFenceNames(t *testing.T) {
	group := fence.New(nil)
	if got := group.RaisedBy(); got != "" {
		t.Fatalf("a fresh fence names %q", got)
	}
	group.Raise("first")
	group.Raise("second")
	if got := group.RaisedBy(); got != "first" {
		t.Fatalf("got %q, want first", got)
	}
}

func TestAnOuterGroupsFenceReachesTheStepsOfAGroupInsideIt(t *testing.T) {
	outer := fence.New(nil)
	inner := fence.New(outer)
	outer.Raise("outside")
	if got := inner.RaisedBy(); got != "outside" {
		t.Fatalf("got %q, want outside", got)
	}
	inner.Raise("inside")
	if got := inner.RaisedBy(); got != "inside" {
		t.Fatalf("got %q, want the nearest group's sibling", got)
	}
}
