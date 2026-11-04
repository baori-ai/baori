package events_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
)

func TestNotifyWakesTheSubscriberOfThatRunOnly(t *testing.T) {
	hub := events.NewHub()
	woken, cancelWoken := hub.Subscribe("run-1")
	defer cancelWoken()
	other, cancelOther := hub.Subscribe("run-2")
	defer cancelOther()
	hub.Notify("run-1")
	select {
	case <-woken:
	default:
		t.Errorf("the subscriber of run-1 was not woken")
	}
	select {
	case <-other:
		t.Errorf("the subscriber of run-2 was woken")
	default:
	}
}

func TestNotifyNeverBlocksOnAFullChannel(t *testing.T) {
	hub := events.NewHub()
	ch, cancel := hub.Subscribe("run")
	defer cancel()
	hub.Notify("run")
	hub.Notify("run")
	hub.Notify("run")
	<-ch
	select {
	case <-ch:
		t.Errorf("got a second wake-up, want the one kept")
	default:
	}
}

func TestCancelRemovesTheSubscriber(t *testing.T) {
	hub := events.NewHub()
	first, cancelFirst := hub.Subscribe("run")
	second, cancelSecond := hub.Subscribe("run")
	defer cancelSecond()
	cancelFirst()
	hub.Notify("run")
	select {
	case <-first:
		t.Errorf("a removed subscriber was woken")
	default:
	}
	<-second
	cancelSecond()
	hub.Notify("run")
	select {
	case <-second:
		t.Errorf("a removed subscriber was woken")
	default:
	}
}
