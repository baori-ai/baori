package driver_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/waking"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

const (
	opModify     = "ModifyDBCluster"
	modifyRight  = "rds:ModifyDBCluster"
	resumesAfter = 33 * time.Second
)

// said is one answer to a wake and how long it took on the clock.
type said struct {
	state string
	err   error
	took  time.Duration
}

// sleeper is an environment whose guard answers a wake once its paused run database has resumed on the clock.
type sleeper struct {
	h     *harness
	fake  *fakeAWS
	ref   drivers.EnvironmentRef
	clock *stillClock
	sent  atomic.Int32
	fails atomic.Bool
	board waking.Board
}

func newSleeper(t *testing.T) *sleeper {
	t.Helper()
	fake := newFakeAWS(t)
	trusted := drivertest.NewSigner(t)
	s := &sleeper{fake: fake, clock: newStillClock(noon())}
	s.h = newHarness(t, fake.url, trusted, s.clock)
	setup := s.h.setup(t, trusted, company)
	s.ref = drivertest.Attach(t, setup)
	drivertest.Deploy(t, setup, s.ref, 1)
	fake.invoked = s.function
	return s
}

func (s *sleeper) function(payload []byte) (int, any) {
	event, err := gateevent.Read(payload)
	s.sent.Add(1)
	if err != nil || event.Control != gateevent.WakeDatabase || s.fails.Load() {
		return http.StatusBadRequest, errorCode("InvalidRequestContentException")
	}
	_ = s.clock.Sleep(context.Background(), resumesAfter)
	return http.StatusOK, gateevent.Answer{Control: event.Control}
}

// built is a driver made for one call, as the gate makes one, on the board the connector keeps.
func (s *sleeper) built(t *testing.T) *driver.Driver {
	t.Helper()
	return newHarness(t, s.fake.url, s.h.trusted, s.clock).driver.WakingOn(&s.board)
}

// wake asks count times at once, each through a driver of its own, once no earlier wait stands on the clock.
func (s *sleeper) wake(t *testing.T, count int) <-chan said {
	t.Helper()
	s.clock.sleeping(t, 0)
	answers := make(chan said, count)
	for range count {
		built := s.built(t)
		go func() {
			from := s.clock.Now()
			state, err := built.WakeDatabase(t.Context(), s.ref)
			answers <- said{state: state, err: err, took: s.clock.Now().Sub(from)}
		}()
	}
	return answers
}

func eventually(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for limit := time.After(2 * time.Minute); !holds(); {
		select {
		case <-limit:
			t.Fatalf("waited 2 minutes for %s", what)
		case <-time.After(time.Millisecond):
		}
	}
}

// @obligation AC-94
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC94TwentyWakesAndOneMoreSendOneStatementAndEachIsAnsweredWithinFiveSeconds(t *testing.T) {
	s := newSleeper(t)
	start := s.clock.Now()
	answers := s.wake(t, 20)
	s.clock.sleeping(t, 20+1)
	s.clock.Set(start.Add(5 * time.Second))
	for range 20 {
		if got := <-answers; got.err != nil || got.state != drivers.DatabaseWaking || got.took > 5*time.Second {
			t.Fatalf("AC-94 a wake of a paused database answered %+v", got)
		}
	}
	s.clock.Set(start.Add(resumesAfter + time.Second))
	eventually(t, "the database to resume", func() bool {
		state, err := s.built(t).WakeDatabase(t.Context(), s.ref)
		return err == nil && state == drivers.DatabaseAwake
	})
	s.clock.Set(start.Add(59 * time.Second))
	if got := <-s.wake(t, 1); got.err != nil || got.state != drivers.DatabaseAwake || got.took > 5*time.Second {
		t.Fatalf("AC-94 a wake 59 seconds later answered %+v", got)
	}
	if sent := s.sent.Load(); sent != 1 {
		t.Fatalf("AC-94 the wakes sent %d statements, want 1", sent)
	}
	s.clock.Set(start.Add(62 * time.Second))
	later := s.wake(t, 1)
	s.clock.sleeping(t, 1+1)
	eventually(t, "the second statement", func() bool { return s.sent.Load() == 2 })
	s.clock.Set(start.Add(2 * time.Minute))
	if got, sent := <-later, s.sent.Load(); got.err != nil || sent != 2 {
		t.Fatalf("AC-94 a wake after the minute answered %+v after %d statements", got, sent)
	}
}

func TestAC94AWakeThatFailsAtOnceIsAnErrorAndTheNextOneIsSent(t *testing.T) {
	s := newSleeper(t)
	s.fails.Store(true)
	if got := <-s.wake(t, 1); got.err == nil || got.state != "" || s.sent.Load() != 1 {
		t.Fatalf("AC-94 a wake the guard refused answered %+v after %d statements", got, s.sent.Load())
	}
	s.fails.Store(false)
	from, answers := s.clock.Now(), s.wake(t, 1)
	s.clock.sleeping(t, 1+1)
	eventually(t, "the second statement", func() bool { return s.sent.Load() == 2 })
	s.clock.Set(from.Add(resumesAfter + time.Second))
	if got, sent := <-answers, s.sent.Load(); got.err != nil || sent != 2 {
		t.Fatalf("AC-94 the next wake answered %+v after %d statements", got, sent)
	}
	if _, err := s.h.driver.WakeDatabase(t.Context(), drivers.EnvironmentRef{}); err == nil {
		t.Error("AC-94 a wake of no environment was answered")
	}
}

func TestAC93WithTheRightMissingSetSleepAloneFailsAndNamesIt(t *testing.T) {
	s := newSleeper(t)
	for _, mode := range []string{drivers.SleepStayAwake, drivers.SleepPause} {
		if err := s.h.driver.SetSleep(t.Context(), s.ref, mode); err != nil {
			t.Fatalf("AC-93 %s with the right: %v", mode, err)
		}
	}
	if modes := s.modes(); !slices.Equal(modes, []string{"0.5 ", "0 300"}) {
		t.Fatalf("AC-93 the driver sent the capacities %q", modes)
	}
	s.fake.mu.Lock()
	s.fake.denied = opModify
	s.fake.mu.Unlock()
	var lacks *drivers.MissingRightError
	err := s.h.driver.SetSleep(t.Context(), s.ref, drivers.SleepPause)
	if !errors.As(err, &lacks) || lacks.Right != modifyRight || !strings.Contains(err.Error(), modifyRight) ||
		errors.Unwrap(err) == nil {
		t.Fatalf("AC-93 without the right it gave %v", err)
	}
	from, answers := s.clock.Now(), s.wake(t, 1)
	s.clock.sleeping(t, 1+1)
	eventually(t, "the second statement", func() bool { return s.sent.Load() == 2 })
	s.clock.Set(from.Add(resumesAfter + time.Second))
	if got := <-answers; got.err != nil {
		t.Errorf("AC-93 without the right a wake gave %+v", got)
	}
	drivertest.Deploy(t, s.h.setup(t, s.h.trusted, company), s.ref, 2)
	if err := s.h.driver.SetSleep(t.Context(), drivers.EnvironmentRef{}, drivers.SleepPause); err == nil {
		t.Error("AC-93 the sleep of no environment was set")
	}
}

// modes are the least capacity and the pause of each change of a cluster sent.
func (s *sleeper) modes() []string {
	s.h.recorder.mu.Lock()
	defer s.h.recorder.mu.Unlock()
	found := []string{}
	for _, one := range s.h.recorder.sent {
		if one.action != opModify {
			continue
		}
		form, _ := url.ParseQuery(string(one.body))
		found = append(found, form.Get("ServerlessV2ScalingConfiguration.MinCapacity")+" "+
			form.Get("ServerlessV2ScalingConfiguration.SecondsUntilAutoPause"))
	}
	return found
}

func TestAC93TheRightIsOnBaorisOwnClustersAloneAndNoFunctionHoldsIt(t *testing.T) {
	got := statementOf(t, scoped(t), modifyRight)
	if got.Resource != "arn:aws:rds:*:123456789012:cluster:baori-*" || len(got.Action) != 1 {
		t.Errorf("AC-93 the right sits on %+v", got)
	}
	if strings.Contains(driver.RuntimePolicy(policyAccount, region), modifyRight) {
		t.Error("AC-93 the function's own role holds the right")
	}
}
