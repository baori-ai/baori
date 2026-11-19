package paged

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/pages"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

const (
	idField     = "id"
	ordersField = "orders"
	readAccess  = "read"
)

const (
	afterField = "after"
	nextField  = "next"
)

// orders is a fake paged source of n orders, size a page, its cursor the place of the next order.
func orders(n, size int) pages.Reader {
	return pages.Reader{
		Fields: pages.Fields{Bookmark: afterField, Next: nextField, Items: ordersField},
		Call: func(_ context.Context, input map[string]any) (map[string]any, error) {
			from := 0
			if after, ok := input[afterField].(string); ok {
				if after == "broken" {
					return nil, errors.New("the far side is down")
				}
				_, _ = fmt.Sscanf(after, "p%d", &from)
			}
			found := []any{}
			for i := from; i < min(from+size, n); i++ {
				found = append(found, map[string]any{idField: fmt.Sprintf("o-%03d", i)})
			}
			answer := map[string]any{ordersField: found}
			if from+size < n {
				answer[nextField] = fmt.Sprintf("p%d", from+size)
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
		s, _ = New(orders(shape.n, shape.size), idField)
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

func TestAC35AnExpiredBookmarkRestartsTheReadWithAnEventAndNoItemTwice(t *testing.T) {
	reader := orders(9, 3)
	far, expired := reader.Call, false
	reader.Call = func(ctx context.Context, input map[string]any) (map[string]any, error) {
		if input[afterField] == "p6" && !expired {
			expired = true
			return nil, fmt.Errorf("the far side: %w", connector.ErrGone)
		}
		return far(ctx, input)
	}
	s, _ := New(reader, idField)
	refused := []string{}
	s.Restarted = func(bookmark string) { refused = append(refused, bookmark) }
	keys := keysFrom(t, s, "")
	if !slices.Equal(refused, []string{"p6"}) {
		t.Errorf("the restart was told %v", refused)
	}
	want := []string{"o-000", "o-001", "o-002", "o-003", "o-004", "o-005", "o-006", "o-007", "o-008"}
	if !slices.Equal(keys, want) {
		t.Errorf("after the restart the keys were %v, want each once %v", keys, want)
	}
}

func TestAC35AReadFromTheStartLeavesOutWhatACheckpointKept(t *testing.T) {
	resumed, _ := New(orders(4, 2), idField)
	resumed.Given("o-000", "o-001")
	page, err := resumed.Next(context.Background(), "")
	if err != nil || len(page.Items) != 2 || page.Items[0].Key != "o-002" {
		t.Errorf("a resumed read gave %+v, %v; want the items the checkpoint did not keep", page, err)
	}
	broken, _ := New(orders(4, 1), idField)
	broken.Given("o-000")
	if _, err := broken.Next(context.Background(), "broken"); err == nil {
		t.Error("a failed page after a skipped one gave no error")
	}
	gone := orders(2, 1)
	gone.Call = func(context.Context, map[string]any) (map[string]any, error) { return nil, connector.ErrGone }
	s, _ := New(gone, idField)
	if _, err := s.Next(context.Background(), "p1"); !errors.Is(err, connector.ErrGone) {
		t.Errorf("a start the far side also refuses gave %v", err)
	}
}

func TestAC5AReadToolWithNoPagesBlockIsOnePageAndAWriteToolIsRefused(t *testing.T) {
	call := func(_ context.Context, _ connections.Tool, _ any) (any, error) {
		return []any{map[string]any{"sku": "a"}, map[string]any{"sku": "b"}}, nil
	}
	s, err := FromTool(connections.Tool{Access: readAccess}, call, nil, "sku", 0)
	if err != nil {
		t.Fatal(err)
	}
	if keys := keysFrom(t, s, ""); !slices.Equal(keys, []string{"a", "b"}) {
		t.Errorf("one page gave %v", keys)
	}
	if _, err := FromTool(connections.Tool{Access: "write"}, call, nil, "sku", 0); !errors.Is(err, ErrNotARead) {
		t.Errorf("a write tool gave %v", err)
	}
	notAList := func(context.Context, connections.Tool, any) (any, error) { return map[string]any{}, nil }
	s, _ = FromTool(connections.Tool{Access: readAccess}, notAList, nil, "sku", 0)
	if _, err := s.Next(context.Background(), ""); !errors.Is(err, ErrNotAListAnswer) {
		t.Errorf("an answer that is no list gave %v", err)
	}
	failing := func(context.Context, connections.Tool, any) (any, error) { return nil, errors.New("down") }
	s, _ = FromTool(connections.Tool{Access: readAccess}, failing, nil, "sku", 0)
	if _, err := s.Next(context.Background(), ""); err == nil {
		t.Error("a failed call gave no error")
	}
	shape := &connections.Pages{Bookmark: afterField, Next: nextField, Items: ordersField, ID: idField}
	paged := connections.Tool{Access: readAccess, Pages: shape}
	s, err = FromTool(paged, func(ctx context.Context, _ connections.Tool, input any) (any, error) {
		fields, _ := input.(map[string]any)
		return orders(3, 2).Call(ctx, fields)
	}, nil, "", 0)
	if err != nil || len(keysFrom(t, s, "")) != 3 {
		t.Errorf("a paged tool keyed by its pages id gave %v", err)
	}
}

func TestAC17AGuardPageSizeIsSentOnlyToAToolThatDeclaresAPageSizeField(t *testing.T) {
	var sent []any
	call := func(ctx context.Context, _ connections.Tool, input any) (any, error) {
		fields, _ := input.(map[string]any)
		sent = append(sent, fields["limit"])
		return orders(3, 2).Call(ctx, fields)
	}
	sized := connections.Tool{Access: readAccess, Pages: &connections.Pages{
		Bookmark: afterField, Next: nextField, Items: ordersField, ID: idField, Size: "limit",
	}}
	s, err := FromTool(sized, call, map[string]any{}, "", 2)
	if err != nil || len(keysFrom(t, s, "")) != 3 || len(sent) == 0 || sent[0] != 2 {
		t.Errorf("a sized tool under page size 2 was sent %v (%v)", sent, err)
	}
	sent = nil
	unsized := connections.Tool{Access: readAccess, Pages: &connections.Pages{
		Bookmark: afterField, Next: nextField, Items: ordersField, ID: idField,
	}}
	s, _ = FromTool(unsized, call, map[string]any{}, "", 2)
	if keysFrom(t, s, ""); len(sent) == 0 || sent[0] != nil {
		t.Errorf("a tool with no page size field was sent %v", sent)
	}
}
