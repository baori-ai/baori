// Package suite lets a conformance harness report to a real test or to a recorder, so a test can run a harness on a
// driver that breaks the contract and read which checks it names, without failing itself.
package suite

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// T is what a harness check reports to: a real test, or a recorder.
type T interface {
	testing.TB
	Run(name string, f func(T)) bool
	// Testing is the real test a driver's harness callbacks are made with.
	Testing() *testing.T
}

// Of reports to a real test.
func Of(t *testing.T) T {
	t.Helper()
	return onTest{t}
}

type onTest struct{ *testing.T }

func (r onTest) Run(name string, f func(T)) bool {
	return r.T.Run(name, func(t *testing.T) { f(onTest{t}) })
}

func (r onTest) Testing() *testing.T {
	return r.T
}

// Record runs f on a recorder beside t and gives every failure f reported, each prefixed by the checks it ran under.
// Cleanups, temporary directories, the environment and logs go to t.
func Record(t *testing.T, f func(T)) []string {
	t.Helper()
	shared := &problems{}
	(&recorder{TB: t, outer: t, shared: shared}).Run("", f)
	return shared.list
}

type problems struct {
	mu   sync.Mutex
	list []string
}

type recorder struct {
	testing.TB
	outer   *testing.T
	shared  *problems
	name    string
	failed  bool
	skipped bool
}

func (r *recorder) Testing() *testing.T {
	return r.outer
}

func (r *recorder) Run(name string, f func(T)) bool {
	child := &recorder{TB: r.outer, outer: r.outer, shared: r.shared, name: strings.TrimPrefix(r.name+"/"+name, "/")}
	done := make(chan struct{})
	go func() {
		defer close(done)
		f(child)
	}()
	<-done
	if child.failed {
		r.failed = true
	}
	return !child.failed
}

func (r *recorder) Errorf(format string, args ...any) {
	r.Error(fmt.Sprintf(format, args...))
}

func (r *recorder) Error(args ...any) {
	r.failed = true
	r.shared.mu.Lock()
	defer r.shared.mu.Unlock()
	r.shared.list = append(r.shared.list, r.name+": "+fmt.Sprint(args...))
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	runtime.Goexit()
}

func (r *recorder) Fatal(args ...any) {
	r.Error(args...)
	runtime.Goexit()
}

func (r *recorder) Fail() {
	r.Error("failed")
}

func (r *recorder) FailNow() {
	r.Fatal("failed")
}

func (r *recorder) Failed() bool {
	return r.failed
}

func (r *recorder) Skip(...any) {
	r.SkipNow()
}

func (r *recorder) Skipf(string, ...any) {
	r.SkipNow()
}

func (r *recorder) SkipNow() {
	r.skipped = true
	runtime.Goexit()
}

func (r *recorder) Skipped() bool {
	return r.skipped
}

func (r *recorder) Helper() {}
