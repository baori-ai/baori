package door_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

var errDown = errors.New("the database did not answer")

const firstRun = "run_1"

func TestTD01M75WA8BMAc25TwoGuardsOnOneStoreStartOneRunAndTheOtherIsTold409(t *testing.T) {
	shared := memory.New()
	first, second := door.NewRepeats(shared), door.NewRepeats(shared)
	var started atomic.Int64
	inStart, release := make(chan struct{}), make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		answer, err := first.Once(repeatKey("k-1", "{}"), func() (string, error) {
			close(inStart)
			<-release
			return counting(&started)()
		})
		if err != nil || answer.RunID != firstRun {
			t.Errorf("the first guard gave %+v and %v", answer, err)
		}
	})
	<-inStart
	_, err := second.Once(repeatKey("k-1", "{}"), counting(&started))
	status, sentence, refused := door.RepeatRefused(err, "/refunds")
	if !errors.Is(err, door.ErrPending) || status != http.StatusConflict || !refused || sentence != door.Pending {
		t.Errorf("the second guard gave %v, %d and %q, want 409 with a sentence", err, status, sentence)
	}
	close(release)
	group.Wait()
	replayedOnce(t, second, &started)
}

func replayedOnce(t *testing.T, second *door.Repeats, started *atomic.Int64) {
	t.Helper()
	again, err := second.Once(repeatKey("k-1", "{}"), counting(started))
	if err != nil || again.RunID != firstRun || !again.Replayed || started.Load() != 1 {
		t.Errorf("once started the second guard gave %+v and %v with %d runs", again, err, started.Load())
	}
}

func TestTD01M75WA8BMAc26ARestartOnTheSameStoreReplaysTheFirstRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage", "baori.db")
	before, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	var started atomic.Int64
	first, _ := door.NewRepeats(before).Once(repeatKey("k-1", "{}"), counting(&started))
	_ = before.Close()
	after, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = after.Close() }()
	again, err := door.NewRepeats(after).Once(repeatKey("k-1", "{}"), counting(&started))
	if err != nil || again.RunID != first.RunID || !again.Replayed || started.Load() != 1 {
		t.Errorf("after the restart got %+v and %v with %d runs, want %s replayed", again, err, started.Load(),
			first.RunID)
	}
}

func TestTD01M75WA8BMAc29AStoreThatCannotBeReachedRefuses503AndStartsNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage", "baori.db")
	gone, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	_ = gone.Close()
	var started atomic.Int64
	_, err = door.NewRepeats(gone).Once(repeatKey("k-1", "{}"), counting(&started))
	status, sentence, refused := door.RepeatRefused(err, "/refunds")
	if !errors.Is(err, door.ErrStoreDown) || status != http.StatusServiceUnavailable || !refused || started.Load() != 0 {
		t.Errorf("got %v and %d with %d runs, want 503 and nothing started", err, status, started.Load())
	}
	if sentence != door.StoreDown {
		t.Errorf("got %q, want the plain reason", sentence)
	}
	if _, _, refused := door.RepeatRefused(errDown, "/refunds"); refused {
		t.Error("another error was taken for a refusal")
	}
}
