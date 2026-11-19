package pages

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// source is a fake paged source of n records, size a page, its cursor the index of the next record as text.
type source struct {
	records, size int
	failAt        string
	calls         int
}

func (s *source) call(_ context.Context, input map[string]any) (map[string]any, error) {
	s.calls++
	from := 0
	if cursor, ok := input["cursor"].(string); ok {
		if cursor == s.failAt {
			return nil, errors.New("the far side is down")
		}
		_, _ = fmt.Sscanf(cursor, "c%d", &from)
	}
	items := []any{}
	for i := from; i < min(from+s.size, s.records); i++ {
		items = append(items, fmt.Sprintf("r%03d", i))
	}
	answer := map[string]any{itemsField: items}
	if from+s.size < s.records {
		answer[nextField] = fmt.Sprintf("c%d", from+s.size)
	}
	return answer, nil
}

const (
	itemsField = "items"
	nextField  = "next"
)

// fieldsOf is the fields of the fake source.
func fieldsOf() Fields {
	return Fields{Bookmark: "cursor", Next: nextField, Items: itemsField, Done: "done", Size: "limit"}
}

func readAll(t *testing.T, r Reader, from string, into *[]any) (string, error) {
	t.Helper()
	return r.All(context.Background(), from, func(items []any) error {
		*into = append(*into, items...)
		return nil
	})
}

// resumed reads the first page, then the rest from its bookmark, as a reader stopped after one page would.
func resumed(t *testing.T, records, size int) []any {
	t.Helper()
	stopped := &source{records: records, size: size}
	r := Reader{Fields: fieldsOf(), Call: stopped.call}
	first, err := r.Next(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	got := slices.Clone(first.Items)
	if first.Last {
		return got
	}
	if _, err := readAll(t, r, first.Bookmark, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAC5AReadStoppedMidwayGoesOnFromItsBookmarkWithNoRecordLostOrReadTwice(t *testing.T) {
	for _, shape := range []struct{ records, size int }{{0, 5}, {10, 5}, {12, 5}, {1, 1}} {
		t.Run(fmt.Sprintf("%d records in pages of %d", shape.records, shape.size), func(t *testing.T) {
			var want []any
			whole := &source{records: shape.records, size: shape.size}
			if _, err := readAll(t, Reader{Fields: fieldsOf(), Call: whole.call}, "", &want); err != nil ||
				len(want) != shape.records {
				t.Fatalf("a whole read gave %d records (%v)", len(want), err)
			}
			if got := resumed(t, shape.records, shape.size); !slices.Equal(got, want) {
				t.Errorf("the resumed read gave %v, want %v", got, want)
			}
		})
	}
}

func TestAC5AFailedPageGivesTheBookmarkTheReadStartedFromAndSendsTheFixedInput(t *testing.T) {
	s := &source{records: 10, size: 3, failAt: "c6"}
	var sent []map[string]any
	r := Reader{
		Fields: fieldsOf(), Input: map[string]any{"folder": "f"}, PageSize: 3,
		Call: func(ctx context.Context, input map[string]any) (map[string]any, error) {
			sent = append(sent, input)
			return s.call(ctx, input)
		},
	}
	var got []any
	if after, err := readAll(t, r, "c3", &got); err == nil || after != "c3" {
		t.Errorf("a failed page gave %q %v", after, err)
	}
	if sent[0]["folder"] != "f" || sent[0]["limit"] != 3 || sent[0]["cursor"] != "c3" {
		t.Errorf("the first page was asked with %v", sent[0])
	}
	refused := errors.New("refused")
	if _, err := r.All(context.Background(), "", func([]any) error { return refused }); !errors.Is(err, refused) {
		t.Errorf("a refused page gave %v", err)
	}
}

func TestADoneBookmarkEndsTheReadAndAnUnchangedOneToo(t *testing.T) {
	answer := map[string]any{itemsField: []any{1}, "done": "https://graph.example/delta?$deltatoken=d1"}
	if after, last := Turn(fieldsOf(), answer, "a", 1); after != "d1" || !last {
		t.Errorf("a done link gave %q %v", after, last)
	}
	if after, last := Turn(fieldsOf(), map[string]any{nextField: "a"}, "a", 1); after != "a" || !last {
		t.Errorf("the same bookmark gave %q %v", after, last)
	}
	if after, last := Turn(fieldsOf(), map[string]any{}, "a", 1); after != "a" || !last {
		t.Errorf("no next gave %q %v", after, last)
	}
	if got := MarkerIn("https://x.example/root/delta(token='t9')"); got != "t9" {
		t.Errorf("a delta call gave %q", got)
	}
	if got := MarkerIn(7); got != "" {
		t.Errorf("a number gave %q", got)
	}
}

func TestAReadNeverPassesTheBoundOfPages(t *testing.T) {
	calls := 0
	r := Reader{Fields: fieldsOf(), Call: func(context.Context, map[string]any) (map[string]any, error) {
		calls++
		return map[string]any{itemsField: []any{calls}, nextField: fmt.Sprintf("c%d", calls)}, nil
	}}
	var got []any
	if _, err := readAll(t, r, "", &got); err != nil || calls != MaxPages {
		t.Errorf("an endless source was read %d times (%v)", calls, err)
	}
}

func TestAC17AGuardPageSizeIsSentOnlyWhenTheToolDeclaresAPageSizeFieldAndACapIsSet(t *testing.T) {
	sized := Fields{Size: "limit"}
	for _, tc := range []struct {
		fields Fields
		capped int
		want   int
	}{{sized, 3, 3}, {sized, 0, 0}, {Fields{}, 3, 0}} {
		if got := SizeFor(tc.fields, tc.capped); got != tc.want {
			t.Fatalf("SizeFor(%+v, %d) = %d, want %d", tc.fields, tc.capped, got, tc.want)
		}
	}
}
