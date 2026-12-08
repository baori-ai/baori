package licencefeed_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/licencefeed"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const day = 24 * time.Hour

func start() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) }

// moving is the one clock the test sets.
type moving struct {
	mu sync.Mutex
	at time.Time
}

func (m *moving) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.at
}

func (m *moving) set(at time.Time) {
	m.mu.Lock()
	m.at = at
	m.mu.Unlock()
}

func (m *moving) Sleep(context.Context, time.Duration) error { return nil }

type rig struct {
	kit    licencetest.Kit
	dir    string
	at     *moving
	runs   *licence.Runs
	feed   *licencefeed.Feed
	logged []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{kit: licencetest.New(t, licence.Momo), dir: t.TempDir(), at: &moving{at: start()}}
	clock := licence.NewClock(r.at.Now, r.dir)
	renewer := licence.Renewer{Keys: r.kit.Keys(t), Dir: r.dir, Clock: clock}
	r.runs = licence.NewRuns(r.kit.Keys(t), licence.Folder{Dir: r.dir}, licence.ModeGuard, clock)
	r.feed = licencefeed.New(renewer, func(format string, args ...any) {
		r.logged = append(r.logged, strings.TrimSpace(format))
		for _, arg := range args {
			if err, ok := arg.(error); ok {
				r.logged = append(r.logged, err.Error())
			}
		}
	})
	return r
}

func (r *rig) admitted(t *testing.T) bool {
	t.Helper()
	p := &plan.Plan{Plan: 1, Agent: licence.Momo, Version: "1.0.0"}
	return r.runs.AdmitPlan(p) == nil
}

func (r *rig) issued(t *testing.T, kit licencetest.Kit, at time.Time, state string) string {
	t.Helper()
	return string(kit.Sign(t, kit.Licence(at, state)))
}

// @obligation AC-43
// TestAC43AWeeklyRenewalKeepsALicenceAliveThroughAThreeWeekOutage renews each week, then lets the sync stop: the last
// renewal still runs three weeks on, and with no renewal at all the first licence is over at day 30.
func TestAC43AWeeklyRenewalKeepsALicenceAliveThroughAThreeWeekOutage(t *testing.T) {
	r := newRig(t)
	r.feed.Take([]string{r.issued(t, r.kit, start(), licence.AccountOpen)})
	for week := 1; week <= 2; week++ {
		r.at.set(start().Add(time.Duration(week) * 7 * day))
		r.feed.Take([]string{r.issued(t, r.kit, r.at.Now(), licence.AccountOpen)})
	}
	if r.feed.Taken() != 3 || r.feed.Refused() != 0 {
		t.Fatalf("taken %d and refused %d, want 3 and 0", r.feed.Taken(), r.feed.Refused())
	}
	r.at.set(start().Add(14*day + 21*day))
	if !r.admitted(t) {
		t.Error("the store agent stopped after a three week outage")
	}
	r.at.set(start().Add(14*day + 30*day + time.Second))
	if r.admitted(t) {
		t.Error("the licence ran past its own end")
	}
}

// @obligation AC-43
// TestAC43ALicenceSignedByAnotherKeyIsRefusedEvenWhenEgretRelaysIt counts and logs a licence another key signed,
// never applies it, never puts it in a log, and still takes the good licence beside it.
func TestAC43ALicenceSignedByAnotherKeyIsRefusedEvenWhenEgretRelaysIt(t *testing.T) {
	r := newRig(t)
	other := licencetest.New(t, licence.Momo)
	forged := r.issued(t, other, start(), licence.AccountOpen)
	good := r.issued(t, r.kit, start(), licence.AccountOpen)
	r.feed.Take([]string{forged, "{}", good})
	if r.feed.Taken() != 1 || r.feed.Refused() != 2 {
		t.Fatalf("taken %d and refused %d, want 1 and 2", r.feed.Taken(), r.feed.Refused())
	}
	held, err := os.ReadFile(filepath.Join(r.dir, "momo.json"))
	if err != nil || string(held) != good {
		t.Fatalf("the held licence is not the good one: %v", err)
	}
	if len(r.logged) == 0 {
		t.Error("a refusal was not logged")
	}
	for _, line := range r.logged {
		if strings.Contains(line, "acct_test") || strings.Contains(line, "payload") {
			t.Errorf("a log line carries the licence: %q", line)
		}
	}
}

// @obligation AC-43
// TestAC43AReversedClosedLicenceRunsAgainAtOnce takes a closed licence, which stops the agent, then a newer open one,
// which runs it again with no restart.
func TestAC43AReversedClosedLicenceRunsAgainAtOnce(t *testing.T) {
	r := newRig(t)
	r.at.set(start().Add(3 * day))
	r.feed.Take([]string{r.issued(t, r.kit, start().Add(day), licence.AccountClosed)})
	if r.admitted(t) {
		t.Fatal("a closed licence still ran")
	}
	r.feed.Take([]string{r.issued(t, r.kit, start().Add(2*day), licence.AccountOpen)})
	if !r.admitted(t) {
		t.Error("the reversed licence did not run at once")
	}
}

// @obligation AC-43
// TestAC43ABadLicenceNeverFailsTheWholeSync drives a real sync whose reply holds a forged licence and a good one: the
// sync is delivered, the good licence is taken and the forged one is counted.
func TestAC43ABadLicenceNeverFailsTheWholeSync(t *testing.T) {
	r := newRig(t)
	forged := r.issued(t, licencetest.New(t, licence.Momo), start(), licence.AccountOpen)
	good := r.issued(t, r.kit, start(), licence.AccountOpen)
	body, err := json.Marshal(map[string]any{
		"interval_seconds": 30, "contract_version": "1",
		"licences": []json.RawMessage{json.RawMessage(forged), json.RawMessage(good)},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	nonce := func() string { n++; return "n" + strconv.Itoa(n) }
	client, err := egret.NewClient(server.URL, cryptojob.FromECDSA(key, ""), r.at, server.Client(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	conn := egret.NewConnector(client, &egret.MemoryStore{}, r.at, wakes.Inside{}, func() float64 { return 0 })
	conn.SetLicences(r.feed)
	report := egret.ObservedState{Environment: "p", Release: "r1", Health: egret.HealthOK, At: 1}
	_, _, err = conn.Sync(context.Background(), report)
	if err != nil || errors.Is(err, egret.ErrBackoff) || conn.Outcome() != egret.OutcomeDelivered {
		t.Fatalf("the sync gave %v, want it delivered", err)
	}
	if r.feed.Taken() != 1 || r.feed.Refused() != 1 || !r.admitted(t) {
		t.Errorf("taken %d, refused %d, admitted %v", r.feed.Taken(), r.feed.Refused(), r.admitted(t))
	}
}
