package suite_test

import (
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/suite"
)

func TestAC36ARealTestRunsItsChecksAsSubtests(t *testing.T) {
	reported := suite.Of(t)
	ran := ""
	if !reported.Run("a check", func(t suite.T) { ran = t.Name() }) || ran != t.Name()+"/a_check" {
		t.Fatalf("the subtest ran as %q", ran)
	}
	if reported.Testing() != t {
		t.Fatal("a real test gave another test for its callbacks")
	}
}

func TestAC36ARecorderGivesEveryFailureWithTheChecksItRanUnder(t *testing.T) {
	var callbacks *testing.T
	var failed, skipped, passed bool
	named := suite.Record(t, func(r suite.T) {
		callbacks = r.Testing()
		r.Helper()
		r.Run("errors", func(r suite.T) {
			r.Errorf("one %d", 1)
			r.Fail()
			failed = r.Failed()
		})
		r.Run("fatal", func(r suite.T) { r.Fatalf("two %d", 2) })
		r.Run("fatal plain", func(r suite.T) { r.Fatal("three") })
		r.Run("fail now", func(r suite.T) { r.FailNow() })
		passed = r.Run("skip", func(r suite.T) { r.Skip("not here") })
		r.Run("skipf", func(r suite.T) {
			defer func() { skipped = r.Skipped() }()
			r.Skipf("not %s", "here")
		})
		r.Run("skip now", func(r suite.T) { r.SkipNow() })
	})
	want := []string{"errors: one 1", "errors: failed", "fatal: two 2", "fatal plain: three", "fail now: failed"}
	if !reflect.DeepEqual(named, want) || !failed || !skipped || !passed || callbacks != t || t.Failed() {
		t.Fatalf("recorded %q, failed %v, skipped %v, passed %v", named, failed, skipped, passed)
	}
}
