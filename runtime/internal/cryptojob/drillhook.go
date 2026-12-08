//go:build swapdrill

package cryptojob

import "github.com/baori-ai/baori/runtime/internal/cryptojob/suite"

// UseSuite makes every job read s instead of the embedded suite until restore is called. It exists only in a build
// with the swapdrill tag, for the swap drill (FR-33); a release build has no such function, so nothing can replace the
// embedded suite there. The drill runs one job at a time, never beside other tests.
func UseSuite(s *suite.Suite) (restore func()) {
	before := jobs
	jobs = suiteEngine{suite: func() (*suite.Suite, error) { return s, nil }}
	return func() { jobs = before }
}
