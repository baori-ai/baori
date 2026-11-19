package paged

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/pages"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

const idField = "id"

// orders is a fake paged source of n orders, size a page, its cursor the place of the next order.
func orders(n, size int) pages.Reader {
	return pages.Reader{
		Fields: pages.Fields{Cursor: "after", Next: "next", Items: "orders"},
		Call: func(_ context.Context, input map[string]any) (map[string]any, error) {
			from := 0
			if after, ok := input["after"].(string); ok {
				if after == "broken" {
					return nil, errors.New("the far side is down")
				}
				_, _ = fmt.Sscanf(after, "p%d", &from)
			}
			found := []any{}
			for i := from; i < min(from+size, n); i++ {
				found = append(found, map[string]any{idField: fmt.Sprintf("o-%03d", i)})
			}
			answer := map[string]any{"orders": found}
			if from+size < n {
				answer["next"] = fmt.Sprintf("p%d", from+size)
			}
			return answer, nil
		},
	}
}

// keysFrom reads every page from the bookmark and gives the item keys.
func keysFrom(t *testing.T, s *Source, bookmark string) []string {
	t.Helper()
	keys := []string{}
	for {
		page, err := s.Next(context.Background(), bookmark)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			keys = append(keys, item.Key)
		}
		bookmark = page.Bookmark
		if page.Done {
			return keys
		}
	}
}

func TestAC5ALoopOverAPagedToolStoppedMidwayResumesWithNoRecordLostOrReadTwice(t *testing.T) {
	for _, shape := range []struct{ n, size int }{{0, 4}, {8, 4}, {9, 4}} {
		s, err := New(orders(shape.n, shape.size), idField)
		if err != nil {
			t.Fatal(err)
		}
		whole := keysFrom(t, s, "")
		first, err := s.Next(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		resumed := []string{}
		for _, item := range first.Items {
			resumed = append(resumed, item.Key)
		}
		if !first.Done {
			resumed = append(resumed, keysFrom(t, s, first.Bookmark)...)
		}
		if len(whole) != shape.n || !slices.Equal(resumed, whole) {
			t.Errorf("%d orders: whole %v, resumed %v", shape.n, whole, resumed)
		}
	}
}

func TestAC5ALoopOverAPagedToolKeysByRecordIDAndRefusesWhatItCannotKey(t *testing.T) {
	if _, err := New(orders(1, 1), ""); !errors.Is(err, ErrNoID) {
		t.Errorf("no id field gave %v", err)
	}
	s, _ := New(orders(3, 2), "number")
	if _, err := s.Next(context.Background(), ""); !errors.Is(err, loop.ErrItemKey) {
		t.Errorf("an item with no id gave %v", err)
	}
	s, _ = New(orders(3, 2), idField)
	if _, err := s.Next(context.Background(), "broken"); err == nil {
		t.Error("a failed page gave no error")
	}
}
