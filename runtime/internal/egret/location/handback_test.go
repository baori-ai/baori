package location

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// resting is a cloud that keeps how each run database rests: its least units and its idle seconds.
type resting struct {
	*cloud
	mu    sync.Mutex
	rests map[string][2]float64
}

func (c *resting) SetSleep(ctx context.Context, ref drivers.EnvironmentRef, mode string) error {
	if err := c.cloud.SetSleep(ctx, ref, mode); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rests[ref.ID] = map[string][2]float64{drivers.SleepStayAwake: {0.5, 0}, drivers.SleepPause: {0, 300}}[mode]
	return nil
}

// handRig is a gate with staging and production, each database pausing after 300 idle seconds as it was made.
func handRig(t *testing.T) (*opsRig, *resting) {
	t.Helper()
	r := newOpsRig(t)
	c := &resting{cloud: r.cloud, rests: map[string][2]float64{
		"baori-env-" + staging: {0, 300}, "baori-env-" + Production: {0, 300},
	}}
	r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return c, nil }
	r.start()
	return r, c
}

func (r *opsRig) ends(t *testing.T, key, wish string) sent {
	t.Helper()
	return r.send(t, key, r.ask(OpAccessEnd, with("idempotency_key", wish)))
}

const endWish = "wish-end-0123456789"

// AC-110: an end that failed half way leaves the access open, and the same idempotency key finishes it with no call
// made twice. Only then is Egret refused, also after a restart, while a person still deploys and asks.
//
// @obligation AC-110
func TestAC110AnEndThatFailedHalfWayIsFinishedByTheSameKeyWithNoCallTwice(t *testing.T) {
	r, c := handRig(t)
	failing := &failsOn{resting: c, id: "baori-env-" + staging}
	r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return failing, nil }
	r.start()
	r.send(t, egretKey, r.ask(OpSleepSet, mode(drivers.SleepStayAwake))).good(t)
	failing.broken = true
	if got := r.ends(t, egretKey, endWish); got.code != chain.CodeLocationDriverFailed {
		t.Fatalf("AC-110 the end that failed answered %d %s", got.status, got.raw)
	}
	r.send(t, egretKey, r.ask(OpDatabaseWake, with("environment", Production))).good(t)
	failing.broken = false
	r.start()
	r.ends(t, egretKey, endWish).good(t)
	calls := map[string]int{}
	for _, one := range r.cloud.made() {
		calls[one]++
	}
	for call, times := range map[string]int{
		"wake baori-env-" + Production: 2, "wake baori-env-" + staging: 1,
		drivers.SleepPause + " baori-env-" + staging: 1,
	} {
		if calls[call] != times {
			t.Errorf("AC-110 %s was called %d times, want %d", call, calls[call], times)
		}
	}
	for range 2 {
		for _, operation := range []string{OpStopRaise, OpSleepSet, OpPinnedRead, OpAccessEnd, OpAccessRestore} {
			r.send(t, egretKey, r.ask(operation)).is(t, http.StatusForbidden, chain.CodeGateEgretAccessEnded)
		}
		r.start()
	}
	r.send(t, person, r.ask(OpDatabaseWake)).good(t)
	d := newDeployRig(t, nil)
	d.attached.Dir, d.base.Nonces = r.dir, &NonceFiles{Dir: r.dir}
	d.mount()
	d.send(t, stagingPath, d.upload(t, 1, 1)).is(t, http.StatusCreated, "")
	if got := d.deploy.deployed(); len(got) != 1 {
		t.Errorf("AC-110 the deploy a person signed after the end reached the driver %d times, want once", len(got))
	}
}

// failsOn is a cloud whose wake of one environment fails while it is broken.
type failsOn struct {
	*resting
	id     string
	broken bool
}

func (f *failsOn) WakeDatabase(ctx context.Context, ref drivers.EnvironmentRef) (string, error) {
	if f.broken && ref.ID == f.id {
		return "", errTooLong
	}
	return f.resting.WakeDatabase(ctx, ref)
}

// AC-111: once the access ended Egret cannot give it back, stop or slip through while it ends, and a present person
// can. With the record gone or unreadable Egret is refused as well.
//
// @obligation AC-111
func TestAC111AnEndWaitsForTheOperationsOfEgretThatRun(t *testing.T) {
	r, c := handRig(t)
	slow := &slowRead{resting: c, began: make(chan struct{}), goOn: make(chan struct{}), woken: make(chan string)}
	r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return slow, nil }
	r.start()
	racing, ended := make(chan sent, 1), make(chan sent, 1)
	read, end := r.ask(OpPinnedRead), r.ask(OpAccessEnd)
	go func() { racing <- r.send(t, egretKey, read) }()
	<-slow.began
	go func() { ended <- r.send(t, person, end) }()
	select {
	case got := <-ended:
		t.Fatalf("AC-111 the end did not wait for the operation that runs: %s", got.raw)
	case <-slow.woken:
	}
	var held access
	records := &gateRecords{dir: r.dir}
	if _, err := records.read(accessFolder, accessRecord, &held); err != nil || held.State == accessEnded {
		t.Fatalf("AC-111 the access is %q while an operation of Egret's runs (%v)", held.State, err)
	}
	close(slow.goOn)
	(<-racing).good(t)
	(<-ended).good(t)
	r.send(t, egretKey, r.ask(OpStopRaise)).is(t, http.StatusForbidden, chain.CodeGateEgretAccessEnded)
}

// slowRead is a cloud whose read of the pins says that it began and waits to go on, and which tells each wake.
type slowRead struct {
	*resting
	began, goOn chan struct{}
	woken       chan string
}

func (s *slowRead) ReadPins(ctx context.Context, ref drivers.EnvironmentRef) (contract.PinnedRuns, error) {
	close(s.began)
	<-s.goOn
	return s.resting.ReadPins(ctx, ref)
}

func (s *slowRead) WakeDatabase(ctx context.Context, ref drivers.EnvironmentRef) (string, error) {
	select {
	case s.woken <- ref.ID:
	case <-s.goOn:
	}
	return s.resting.WakeDatabase(ctx, ref)
}

// @obligation AC-111
func TestAC111OnlyAPresentPersonGivesTheAccessBackAndNoRecordIsNoAccess(t *testing.T) {
	r, _ := handRig(t)
	r.send(t, egretKey, r.ask(OpAccessEnd)).good(t)
	for _, operation := range []string{OpAccessRestore, OpStopRaise} {
		r.send(t, egretKey, r.ask(operation)).is(t, http.StatusForbidden, chain.CodeGateEgretAccessEnded)
	}
	if again := r.send(t, person, r.ask(OpAccessEnd)).good(t); again.Outcome != outcomeAlready || again.Result == nil {
		t.Errorf("AC-111 a second end answered %+v", again)
	}
	r.send(t, strictBot, r.ask(OpAccessRestore)).is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	for _, outcome := range []string{outcomeDone, outcomeAlready} {
		if got := r.send(t, person, r.ask(OpAccessRestore)).good(t); got.Outcome != outcome {
			t.Errorf("AC-111 the restore was %s, want %s", got.Outcome, outcome)
		}
	}
	r.send(t, egretKey, r.ask(OpDatabaseWake)).good(t)
	path := filepath.Join(r.dir, accessFolder, accessRecord)
	for name, spoil := range map[string]func() error{
		"gone":       func() error { return os.Remove(path) },
		"unreadable": func() error { return os.WriteFile(path, []byte("{"), 0o600) },
	} {
		if err := spoil(); err != nil {
			t.Fatal(err)
		}
		r.attach(t, place, "third", "baori-env-third")
		if got := r.send(t, egretKey, r.ask(OpStopRaise)); got.code != chain.CodeGateEgretAccessEnded {
			t.Errorf("AC-111 with the record %s Egret got %d %s", name, got.status, got.raw)
		}
	}
	r.send(t, person, r.ask(OpAccessRestore)).good(t)
	r.send(t, egretKey, r.ask(OpDatabaseWake)).good(t)
}

// AC-112: a database a person set to stay awake stays so, one nobody chose for pauses after 300 idle seconds, also
// when Egret had set it to stay awake, and the answer says which is which, the first wait and what to remove.
//
// @obligation AC-112
func TestAC112EachDatabaseIsLeftAsAPersonChoseOrPausingAndTheAnswerSaysWhich(t *testing.T) {
	r, c := handRig(t)
	r.attach(t, berlin, staging, "baori-env-berlin")
	r.send(t, person, r.ask(OpSleepSet, mode(drivers.SleepStayAwake))).good(t)
	r.send(t, egretKey, r.ask(OpSleepSet, with("environment", Production), mode(drivers.SleepStayAwake))).good(t)
	answer := r.ends(t, egretKey, endWish).good(t)
	if c.rests["baori-env-"+staging] != [2]float64{0.5, 0} || c.rests["baori-env-"+Production] != [2]float64{0, 300} {
		t.Fatalf("AC-112 the databases rest as %v", c.rests)
	}
	left := answer.Result.Environments
	slices.SortFunc(left, func(a, b contract.GateUploadHandedBack) int {
		return strings.Compare(string(a.Environment), string(b.Environment))
	})
	want := []contract.GateUploadHandedBack{
		{Environment: Production, State: pausesWhenIdle}, {Environment: staging, State: staysAwake},
	}
	if !slices.Equal(left, want) {
		t.Fatalf("AC-112 the answer says %+v, want %+v", left, want)
	}
	for _, says := range []string{"16 to 33 seconds", "BAORI_EGRET_GATE_KEYS", "handed back too: 1"} {
		if !strings.Contains(*answer.Result.Note, says) {
			t.Errorf("AC-112 the note %q does not say %q", *answer.Result.Note, says)
		}
	}
	if !slices.Contains(r.cloud.made(), "wake baori-env-berlin") {
		t.Error("AC-112 the environment at the other location was not woken")
	}
}

// Egret sets a database to stay awake again after an end of its access stopped half way, past that database. The end
// asked again leaves it pausing when idle, as its answer says.
//
// @obligation AC-112
func TestAC112ASleepSetAfterAnEndStoppedHalfWayIsHandedBackToo(t *testing.T) {
	for _, broken := range []string{staging, Production} {
		r, c := handRig(t)
		failing := &failsOn{resting: c, id: "baori-env-" + broken}
		r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return failing, nil }
		r.start()
		awake := func() {
			for _, environment := range []string{staging, Production} {
				doc := r.ask(OpSleepSet, with("environment", environment), mode(drivers.SleepStayAwake))
				r.send(t, egretKey, doc).good(t)
			}
		}
		awake()
		failing.broken = true
		r.ends(t, egretKey, endWish).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
		awake()
		failing.broken = false
		r.ends(t, egretKey, endWish).good(t)
		for id, rest := range c.rests {
			if rest != [2]float64{0, 300} {
				t.Errorf("AC-112 %s failed and the database of %s rests as %v after the end", broken, id, rest)
			}
		}
	}
}

// losesAnswer is a cloud that does what it is asked, and whose answer never comes.
type losesAnswer struct{ *resting }

func (l *losesAnswer) SetSleep(ctx context.Context, ref drivers.EnvironmentRef, mode string) error {
	return errors.Join(l.resting.SetSleep(ctx, ref, mode), errTooLong)
}

// AWS took the setting and its answer was lost, so the operation failed and the database stays awake. The end of
// Egret's access still puts it back. A setting AWS refused for a missing right was never made, and nothing is put back.
//
// @obligation AC-112
func TestAC112ASettingWhoseAnswerWasLostIsHandedBack(t *testing.T) {
	r, c := handRig(t)
	r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return &losesAnswer{c}, nil }
	r.start()
	if got := r.send(t, egretKey, r.ask(OpSleepSet, mode(drivers.SleepStayAwake))); got.status < http.StatusBadRequest {
		t.Fatalf("AC-112 a setting with no answer gave %d", got.status)
	}
	r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return c, nil }
	c.lacks = "rds:ModifyDBCluster"
	r.start()
	onProduction := with("environment", Production)
	r.send(t, person, r.ask(OpSleepSet, onProduction, mode(drivers.SleepStayAwake)))
	c.lacks = ""
	r.ends(t, egretKey, endWish).good(t)
	if rest := c.rests["baori-env-"+staging]; rest != [2]float64{0, 300} {
		t.Errorf("AC-112 the database rests as %v after the end of Egret's access", rest)
	}
	for _, call := range r.cloud.made() {
		if strings.HasSuffix(call, Production) && !strings.HasPrefix(call, "wake ") {
			t.Errorf("AC-112 a database nobody changed was changed: %s", call)
		}
	}
}
