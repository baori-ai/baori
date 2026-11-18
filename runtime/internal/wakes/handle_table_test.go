package wakes_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

func TestAC84AC102AnUnreadableTableOrARouteThisGuardCannotFireFailsTheWakeAndCancelsNothing(t *testing.T) {
	sync := hourly(entries.KindSync)
	wake := wakes.Wake{Kind: wakes.KindRoute, Name: wakes.RouteName(sync), At: slot()}
	unread := newRig()
	unread.unread = errors.New("no such file")
	outcome, err := unread.handler().Handle(context.Background(), wake)
	if outcome != wakes.OutcomeFailed || err == nil || !strings.Contains(err.Error(), "not cancelled") {
		t.Errorf("an unreadable table gave %s and %v", outcome, err)
	}
	unfired := newRig()
	unfired.held = []entries.Route{sync}
	outcome, err = unfired.handler().Handle(context.Background(), wake)
	if outcome != wakes.OutcomeFailed || err == nil || !strings.Contains(err.Error(), "sync hourly UTC") {
		t.Errorf("a sync route with no sync service gave %s and %v", outcome, err)
	}
	if !strings.Contains(unfired.logs.String(), `"route":"sync hourly UTC"`) {
		t.Errorf("the log lacks the route: %s", unfired.logs.String())
	}
	cancelledNothing(t, unread, unfired)
}

func cancelledNothing(t *testing.T, rigs ...*rig) {
	t.Helper()
	for _, r := range rigs {
		if cancels := r.recorder.Of(wakestest.VerbCancel); len(cancels) != 0 || r.starter.started != 0 {
			t.Errorf("a failed wake cancelled %+v and started %d", cancels, r.starter.started)
		}
	}
}
