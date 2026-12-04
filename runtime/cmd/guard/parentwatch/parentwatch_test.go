package parentwatch_test

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/parentwatch"
)

// stopped says whether the context ends within a moment.
func stopped(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

func TestAC1903TheParentPidFlagIsTakenOutAndOnlyWhenGiven(t *testing.T) {
	for _, c := range []struct {
		args []string
		pid  int
		rest string
	}{
		{[]string{"--mode=live", "--parent-pid", "4242", "--store=memory"}, 4242, "--mode=live --store=memory"},
		{[]string{"--parent-pid=7"}, 7, ""},
		{[]string{"--addr=127.0.0.1:0"}, 0, "--addr=127.0.0.1:0"},
	} {
		pid, rest, err := parentwatch.Take(c.args)
		if err != nil || pid != c.pid || strings.Join(rest, " ") != c.rest {
			t.Errorf("%v read %d, %v, %v", c.args, pid, rest, err)
		}
	}
	_, _, err := parentwatch.Take([]string{"--parent-pid", "soon"})
	if err == nil || !strings.Contains(err.Error(), "soon") {
		t.Errorf("a bad process number answered %v", err)
	}
}

func TestAC1903AGuardWithAParentPidStopsWhenStandardInputClosesOrItsParentChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here := func() int { return 4242 }
		reader, writer := io.Pipe()
		ctx, release := parentwatch.Watch(context.Background(), 4242, reader, here, 10*time.Millisecond)
		defer release()
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Fatal("the guard stopped with its parent there and its input open")
		}
		_ = writer.Close()
		if !stopped(ctx) {
			t.Error("the guard kept running after its standard input closed")
		}
		open, openWriter := io.Pipe()
		defer func() { _ = openWriter.Close() }()
		var parent sync.Mutex
		current := 4242
		moved := func() int {
			parent.Lock()
			defer parent.Unlock()
			return current
		}
		ctx, release = parentwatch.Watch(context.Background(), 4242, open, moved, 10*time.Millisecond)
		defer release()
		parent.Lock()
		current = 1
		parent.Unlock()
		if !stopped(ctx) {
			t.Error("the guard kept running after its parent changed")
		}
	})
}

func TestAC1903WithoutTheFlagAGuardKeepsRunningWithStandardInputClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		_ = writer.Close()
		ctx, release := parentwatch.Watch(context.Background(), 0, reader, func() int { return 1 }, time.Millisecond)
		defer release()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Error("a guard without --parent-pid stopped")
		}
	})
}
