//go:build swapdrill

package drill

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// Swap is one switch of the drill: the lock at Lock of job Job (Lock is 0 for a job with one algorithm).
type Swap struct {
	Job  suite.Job
	Lock int
}

func (w Swap) String() string {
	if w.Job == suite.JobSignLongLived {
		return fmt.Sprintf("%s lock %d", w.Job, w.Lock+1)
	}
	return string(w.Job)
}

// Swaps lists every switch of s: each job but transit, and each lock of a job with several. Transit names a TLS key
// exchange group that Go's TLS stack carries out, not a driver, so no drill driver can stand in for it.
func Swaps(s *suite.Suite) []Swap {
	var out []Swap
	for _, j := range suite.Jobs() {
		if j == suite.JobTransit {
			continue
		}
		for i := range s.Algorithms(j) {
			out = append(out, Swap{Job: j, Lock: i})
		}
	}
	return out
}

// Switch returns a copy of the suite file base with the swap's algorithm replaced by name and the replaced one added
// to stillAccepted for the job until until. base itself is never changed.
func Switch(base []byte, w Swap, name string, until time.Time) ([]byte, error) {
	s, err := suite.Parse(base)
	if err != nil {
		return nil, err
	}
	names := s.Algorithms(w.Job)
	if w.Lock < 0 || w.Lock >= len(names) {
		return nil, fmt.Errorf("the suite has no %s", w)
	}
	old := names[w.Lock]
	names[w.Lock] = name
	var file map[string]any
	if err := json.Unmarshal(base, &file); err != nil {
		return nil, err
	}
	if err := setJob(file, w.Job, names); err != nil {
		return nil, err
	}
	accepted, _ := file["stillAccepted"].([]any)
	file["stillAccepted"] = append(accepted, map[string]any{
		"job": string(w.Job), "algorithm": old, "endDate": until.UTC().Format(time.DateOnly),
	})
	return json.Marshal(file)
}

func setJob(file map[string]any, j suite.Job, names []string) error {
	joined := names[0]
	for _, n := range names[1:] {
		joined += "+" + n
	}
	group := map[suite.Job][2]string{
		suite.JobSignLongLived: {"signing", "longLived"}, suite.JobSignRequest: {"signing", "request"},
		suite.JobSeal: {"sealing", "cipher"},
	}
	path, nested := group[j]
	if !nested {
		file[string(j)] = joined
		return nil
	}
	inner, ok := file[path[0]].(map[string]any)
	if !ok {
		return fmt.Errorf("the suite has no %s group", path[0])
	}
	inner[path[1]] = joined
	return nil
}

// Use makes every job read s until restore is called; cryptojob.UseSuite in a swapdrill build.
type Use func(s *suite.Suite) (restore func())

// sample is the data one swap makes before the switch and checks during and after it.
type sample interface {
	before() error
	during() error
	after() error
}

// Step runs one swap: sample data under the original suite, the switch to the driver called name, and the switch
// back. It returns nil only when the data made before still opens or verifies at each point and the job really used
// the drill driver while switched. Errors name the swap only, never a key or a value.
func Step(base []byte, w Swap, name string, now time.Time, use Use) error {
	original, err := checked(base)
	if err != nil {
		return fmt.Errorf("%s: the original suite: %w", w, err)
	}
	copied, err := Switch(base, w, name, now.AddDate(1, 0, 0))
	if err != nil {
		return fmt.Errorf("%s: %w", w, err)
	}
	switched, err := checked(copied)
	if err != nil {
		return fmt.Errorf("%s: the switched suite: %w", w, err)
	}
	data, err := sampleFor(w, original, name, now)
	if err != nil {
		return err
	}
	for _, phase := range []struct {
		name string
		s    *suite.Suite
		run  func() error
	}{
		{"before the switch", original, data.before},
		{"during the switch", switched, data.during},
		{"after switching back", original, data.after},
	} {
		restore := use(phase.s)
		err := phase.run()
		restore()
		if err != nil {
			return fmt.Errorf("%s %s: %w", w, phase.name, err)
		}
	}
	return nil
}

// Run runs Step for every swap of base, one after another, and returns each failure.
func Run(base []byte, name string, now time.Time, use Use) []error {
	s, err := suite.Parse(base)
	if err != nil {
		return []error{err}
	}
	var failed []error
	for _, w := range Swaps(s) {
		if err := Step(base, w, name, now, use); err != nil {
			failed = append(failed, err)
		}
	}
	return failed
}

// drillBuild is what a swapdrill build carries: the release algorithms (transit's key exchange is a TLS group, not a
// driver) and every registered driver.
func drillBuild(name string) bool { return suite.Production(name) || driver.Registered(name) }

func checked(b []byte) (*suite.Suite, error) {
	s, err := suite.Parse(b)
	if err != nil {
		return nil, err
	}
	if err := s.Validate(time.Now(), drillBuild); err != nil {
		return nil, err
	}
	return s, nil
}

func sampleFor(w Swap, original *suite.Suite, name string, now time.Time) (sample, error) {
	old := original.Algorithms(w.Job)[w.Lock]
	switch w.Job {
	case suite.JobSeal:
		return &sealSample{old: old, name: name, now: now}, nil
	case suite.JobSignLongLived, suite.JobSignRequest:
		return &signSample{job: w.Job, old: old, name: name}, nil
	case suite.JobMAC, suite.JobKeyedDigest, suite.JobKDF, suite.JobDigest:
		return &valueSample{job: w.Job, name: name}, nil
	case suite.JobTransit:
		return nil, fmt.Errorf("%s: transit names a TLS group, which no drill driver stands in for", w)
	default:
		return nil, fmt.Errorf("%s: the drill has no sample for this job", w)
	}
}
