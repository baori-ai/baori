package engine

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAResumeThatStartsWhileWaitIsWaitingIsCountedWithoutARace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := New(Options{Store: memory.New()})
		defer e.Close()
		hold := make(chan struct{})
		var later atomic.Bool
		e.spawn(func(context.Context) { <-hold })
		waited := make(chan struct{})
		go func() {
			e.Wait()
			close(waited)
		}()
		spawned := make(chan struct{})
		go func() {
			<-hold
			time.Sleep(time.Millisecond)
			e.spawn(func(context.Context) { later.Store(true) })
			close(spawned)
		}()
		time.Sleep(time.Millisecond)
		close(hold)
		<-waited
		<-spawned
		e.Wait()
		if !later.Load() {
			t.Fatal("the resume that started while Wait was waiting never ran before the last Wait returned")
		}
	})
}
