package desktable_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"
)

// sweepOnly lets the sweep of expired rows through and breaks every other statement.
func sweepOnly(query string) string {
	if strings.HasPrefix(query, "DELETE FROM front_desk WHERE expires_at <=") {
		return query
	}
	return "NOT SQL"
}

func TestAStatementThatFailsAfterTheSweepAnswersUnreachable(t *testing.T) {
	noon := time.Unix(0, noonNanos).UTC()
	desk := desktable.New(desktable.Dialect{DB: rawDB(t), Q: sweepOnly, Now: func() time.Time { return noon }})
	ctx := context.Background()
	k := frontdesk.Key{Tenant: "t1", Kind: frontdesk.TicketCheck, Name: "run/path/1"}
	item := frontdesk.Item{Key: k, Value: []byte(`1`), ExpiresAt: noon.Add(time.Hour)}
	_, put := desk.Put(ctx, frontdesk.Put{Item: item})
	_, counted := desk.Increment(ctx, k, 1, noon.Add(time.Hour))
	_, swapped := desk.Swap(ctx, k, frontdesk.Match{Value: []byte(`1`), ExpiresAt: item.ExpiresAt}, &item)
	for _, err := range []error{put, counted, swapped} {
		if !errors.Is(err, frontdesk.ErrUnreachable) {
			t.Fatalf("a failed statement gave %v, want unreachable", err)
		}
	}
}

func TestASwapOfAKeyOffTheListIsRefusedBeforeAnyStatement(t *testing.T) {
	desk := desktable.New(desktable.Dialect{DB: rawDB(t), Q: same, Now: time.Now})
	unknown := frontdesk.Key{Kind: "nothing", Name: "x"}
	if _, err := desk.Swap(context.Background(), unknown, frontdesk.Match{}, nil); !errors.Is(err, frontdesk.ErrRefused) {
		t.Fatalf("a swap of an unknown kind gave %v", err)
	}
}
