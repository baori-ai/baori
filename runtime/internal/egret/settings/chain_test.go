package settings

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

// head is an applied version at sequence 5 with the digest of its payload.
func head() Applied {
	payload := []byte(`{"sequence":5}`)
	return Applied{Agent: agentRefund, Environment: "production", Sequence: 5, Digest: DigestOf(payload), Payload: payload}
}

// @obligation AC-10
// A sequence at or below the one applied is stale, whatever its previous digest.
func TestAC10ASequenceAtOrBelowTheAppliedIsStale(t *testing.T) {
	applied := head()
	for _, sequence := range []int64{5, 4, 1} {
		digest := DigestOf([]byte(strconv.FormatInt(sequence, 10)))
		if got := Next(applied, true, sequence, applied.Digest, digest); got != Stale {
			t.Errorf("sequence %d: got %s, want %s", sequence, got, Stale)
		}
	}
}

// @obligation AC-11
// The applied version sent again is already applied, never stale and never an error.
func TestAC11TheAppliedVersionAgainIsAlreadyApplied(t *testing.T) {
	applied := head()
	if got := Next(applied, true, applied.Sequence, "sha256:"+hex64("0"), applied.Digest); got != AlreadyApplied {
		t.Fatalf("got %s, want %s", got, AlreadyApplied)
	}
}

// @obligation AC-19
// N+1 or a skipped N+2 naming another previous digest is chain-broken; N+2 naming the applied digest links.
func TestAC19ThePreviousDigestMustNameTheAppliedVersion(t *testing.T) {
	applied := head()
	other := "sha256:" + hex64("b")
	for _, sequence := range []int64{6, 7} {
		if got := Next(applied, true, sequence, other, DigestOf([]byte(strconv.FormatInt(sequence, 10)))); got != Broken {
			t.Errorf("sequence %d naming another digest: got %s, want %s", sequence, got, Broken)
		}
	}
	if got := Next(applied, true, 7, applied.Digest, DigestOf([]byte("seven"))); got != Accept {
		t.Fatalf("a skipped sequence naming the applied digest: got %s, want %s", got, Accept)
	}
	if got := Next(Applied{}, false, 3, other, DigestOf([]byte("first"))); got != Accept {
		t.Fatalf("the first version a server sees: got %s, want %s", got, Accept)
	}
	if DigestOf([]byte("abc")) != "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal("DigestOf is not SHA-256 over the exact bytes")
	}
}

// @obligation AC-10
// The applied versions survive a restart, each agent and environment apart, in a 0600 file beside road-sequences.json.
func TestAC10AppliedVersionsSurviveARestartPerAgentAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	first := &Store{Dir: dir}
	applied := head()
	staging := applied
	staging.Environment, staging.Sequence = "staging", 1
	must(t, first.Put(applied))
	must(t, first.Put(staging))
	again := &Store{Dir: dir}
	got, found, err := again.Get(agentRefund, "production")
	failIf(t, err != nil || !found || got.Sequence != 5 || got.Digest != applied.Digest,
		"got %+v %v %v, want sequence 5 back", got, found, err)
	kept, _, _ := again.Get(agentRefund, "staging")
	failIf(t, kept.Sequence != 1, "got staging %d, want 1 kept apart", kept.Sequence)
	_, shared, _ := again.Get("billing", "production")
	failIf(t, shared, "another agent shares the stream")
	info, err := os.Stat(filepath.Join(dir, AppliedFile))
	failIf(t, err != nil || info.Mode().Perm() != 0o600, "got %v %v, want a 0600 file", info, err)
	must(t, again.Remove(agentRefund, "staging"))
	_, back, _ := (&Store{Dir: dir}).Get(agentRefund, "staging")
	failIf(t, back, "a removed version came back")
	failIf(t, (&Store{Dir: "/dev/null/none"}).Put(applied) == nil, "an unwritable folder took a version")
}

// @obligation AC-11
// One lock per agent and environment: two holders of one stream never overlap, released at a barrier, while another
// stream is not held up.
func TestAC11OneLockPerAgentAndEnvironment(t *testing.T) {
	var locks Locks
	release := locks.Lock(agentRefund, "production")
	other := make(chan struct{})
	go func() {
		defer close(other)
		locks.Lock(agentRefund, "staging")()
	}()
	<-other
	start, entered := make(chan struct{}), make(chan struct{})
	go func() {
		<-start
		defer locks.Lock(agentRefund, "production")()
		close(entered)
	}()
	close(start)
	select {
	case <-entered:
		t.Fatal("a second holder entered while the stream was held")
	default:
	}
	release()
	<-entered
	var wait sync.WaitGroup
	counter := 0
	for range 20 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			defer locks.Lock(agentRefund, "production")()
			counter++
		}()
	}
	wait.Wait()
	if counter != 20 {
		t.Fatalf("got %d, want 20", counter)
	}
}
