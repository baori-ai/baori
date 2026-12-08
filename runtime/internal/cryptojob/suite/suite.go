// Package suite loads the crypto suite: the one file that names, for each crypto job, the algorithm Baori uses
// (FR-41). The suite is compiled into the binary from packages/contract/crypto/crypto-suite.json; no environment
// variable, peer value or file on disk can replace it, and only the customer's stricter setting can raise its values.
package suite

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Job is one crypto job the suite names an algorithm for.
type Job string

// The eight jobs, with the names the suite file uses.
const (
	JobTransit       Job = "transit"
	JobSignLongLived Job = "signing.longLived"
	JobSignRequest   Job = "signing.request"
	JobSeal          Job = "sealing"
	JobMAC           Job = "mac"
	JobKeyedDigest   Job = "keyedDigest"
	JobKDF           Job = "kdf"
	JobDigest        Job = "digest"
)

// Jobs returns every job in a fixed order.
func Jobs() []Job {
	return []Job{JobTransit, JobSignLongLived, JobSignRequest, JobSeal, JobMAC, JobKeyedDigest, JobKDF, JobDigest}
}

// Version is a suite version, YYYY.MM, compared as two integers so 2027.1 is newer than 2026.12.
type Version struct{ Year, Month int }

var versionPattern = regexp.MustCompile(`^(\d{4})\.(0?[1-9]|1[0-2])$`)

// ParseVersion reads a YYYY.MM suite version.
func ParseVersion(s string) (Version, error) {
	found := versionPattern.FindStringSubmatch(s)
	if found == nil {
		return Version{}, errors.New("a suite version must be YYYY.MM, such as 2026.12")
	}
	year, _ := strconv.Atoi(found[1])
	month, _ := strconv.Atoi(found[2])
	return Version{Year: year, Month: month}, nil
}

// Less reports whether v is older than o.
func (v Version) Less(o Version) bool {
	return v.Year < o.Year || (v.Year == o.Year && v.Month < o.Month)
}

// String prints the version as the suite file writes it, such as 2026.12 or 2027.1.
func (v Version) String() string { return fmt.Sprintf("%d.%d", v.Year, v.Month) }

// Accepted is a stillAccepted entry: an older algorithm a job still reads until its end date, inclusive.
type Accepted struct {
	Job       Job
	Algorithm string
	EndDate   time.Time
}

// inDate reports whether the entry is still accepted at now: through the whole of its end date, in UTC.
func (a Accepted) inDate(now time.Time) bool { return now.Before(a.EndDate.AddDate(0, 0, 1)) }

// Suite is the parsed crypto suite. LongLived is the "+"-split list in file order.
type Suite struct {
	Version, Floor Version
	Transit        struct{ KeyExchange, MinTLS string }
	Signing        struct {
		LongLived []string
		Request   string
	}
	Sealing                       struct{ Cipher string }
	MAC, KeyedDigest, KDF, Digest string
	Spare                         *string
	StillAccepted                 []Accepted
	Rotation                      struct{ ServerKey, MemoryKey time.Duration }
}

// file is the JSON shape of crypto-suite.json.
type file struct {
	Suite   string `json:"suite"`
	Floor   string `json:"floor"`
	Transit struct {
		KeyExchange string `json:"keyExchange"`
		MinTLS      string `json:"minTls"`
	} `json:"transit"`
	Signing struct {
		LongLived string `json:"longLived"`
		Request   string `json:"request"`
	} `json:"signing"`
	Sealing struct {
		Cipher string `json:"cipher"`
	} `json:"sealing"`
	MAC           string  `json:"mac"`
	KeyedDigest   string  `json:"keyedDigest"`
	KDF           string  `json:"kdf"`
	Digest        string  `json:"digest"`
	Spare         *string `json:"spare"`
	StillAccepted []struct {
		Job       Job    `json:"job"`
		Algorithm string `json:"algorithm"`
		EndDate   string `json:"endDate"`
	} `json:"stillAccepted"`
	Rotation struct {
		ServerKey string `json:"serverKey"`
		MemoryKey string `json:"memoryKey"`
	} `json:"rotation"`
}

var periodPattern = regexp.MustCompile(`^[1-9]\d{0,3}d$`)

func parsePeriod(s string) (time.Duration, error) {
	if !periodPattern.MatchString(s) {
		return 0, errors.New("the crypto suite rotation periods must be days, such as 90d")
	}
	days, _ := strconv.Atoi(strings.TrimSuffix(s, "d"))
	return time.Duration(days) * 24 * time.Hour, nil
}

// Parse reads suite bytes without checking algorithms or dates; Validate does that. For tests and the swap drill.
func Parse(b []byte) (*Suite, error) {
	var f file
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&f); err != nil {
		return nil, fmt.Errorf("the crypto suite is not valid JSON of the suite shape: %w", err)
	}
	s := &Suite{MAC: f.MAC, KeyedDigest: f.KeyedDigest, KDF: f.KDF, Digest: f.Digest, Spare: f.Spare}
	var err error
	if s.Version, err = ParseVersion(f.Suite); err != nil {
		return nil, fmt.Errorf("the crypto suite version is wrong: %w", err)
	}
	if s.Floor, err = ParseVersion(f.Floor); err != nil {
		return nil, fmt.Errorf("the crypto suite floor is wrong: %w", err)
	}
	s.Transit.KeyExchange, s.Transit.MinTLS = f.Transit.KeyExchange, f.Transit.MinTLS
	if f.Signing.LongLived != "" {
		s.Signing.LongLived = strings.Split(f.Signing.LongLived, "+")
	}
	s.Signing.Request, s.Sealing.Cipher = f.Signing.Request, f.Sealing.Cipher
	for _, entry := range f.StillAccepted {
		end, err := time.Parse(time.DateOnly, entry.EndDate)
		if err != nil {
			return nil, errors.New("a stillAccepted entry needs an endDate (YYYY-MM-DD); add it")
		}
		s.StillAccepted = append(s.StillAccepted, Accepted{Job: entry.Job, Algorithm: entry.Algorithm, EndDate: end})
	}
	if s.Rotation.ServerKey, err = parsePeriod(f.Rotation.ServerKey); err != nil {
		return nil, err
	}
	if s.Rotation.MemoryKey, err = parsePeriod(f.Rotation.MemoryKey); err != nil {
		return nil, err
	}
	return s, nil
}

// Algorithms returns the algorithms the suite names for a job; signing.longLived gives one per lock, in file order.
func (s *Suite) Algorithms(j Job) []string {
	if j == JobSignLongLived {
		return append([]string(nil), s.Signing.LongLived...)
	}
	named := map[Job]string{
		JobTransit: s.Transit.KeyExchange, JobSignRequest: s.Signing.Request, JobSeal: s.Sealing.Cipher,
		JobMAC: s.MAC, JobKeyedDigest: s.KeyedDigest, JobKDF: s.KDF, JobDigest: s.Digest,
	}
	if name := named[j]; name != "" {
		return []string{name}
	}
	return nil
}

// Accepts reports whether alg may be used for job j at now: the suite's algorithm, or an in-date stillAccepted one.
func (s *Suite) Accepts(j Job, alg string, now time.Time) bool {
	for _, name := range s.Algorithms(j) {
		if name == alg {
			return true
		}
	}
	for _, entry := range s.StillAccepted {
		if entry.Job == j && entry.Algorithm == alg && entry.inDate(now) {
			return true
		}
	}
	return false
}

// CheckRead refuses, in one actionable sentence naming the job and the end date, a read under a stillAccepted
// entry whose end date has passed at now. It returns nil for any other algorithm; Accepts decides those.
func (s *Suite) CheckRead(j Job, alg string, now time.Time) error {
	for _, entry := range s.StillAccepted {
		if entry.Job == j && entry.Algorithm == alg && !entry.inDate(now) {
			return fmt.Errorf("%s for %s was accepted only until %s; re-seal the data with %s",
				alg, j, entry.EndDate.Format(time.DateOnly), strings.Join(s.Algorithms(j), "+"))
		}
	}
	return nil
}

func unregistered(j Job, name string) error {
	if name == "swap-drill" {
		return fmt.Errorf("the crypto suite names swap-drill for %s, but release builds carry no swap-drill driver; "+
			"use the shipped suite", j)
	}
	return fmt.Errorf("the crypto suite names %s for %s, which has no driver; name a registered algorithm", name, j)
}

// Validate refuses, in one sentence, a missing job, an algorithm with no registered driver and a floor above the
// suite version. A passed end date never fails it: an expired entry is only no longer accepted
// (D-01M99DE0R4KVKKWAA7N2R9JZJH), so a deployed server still starts. now is kept for the signature.
func (s *Suite) Validate(_ time.Time, registered func(name string) bool) error {
	if err := s.validateJobs(registered); err != nil {
		return err
	}
	if err := s.validateOld(registered); err != nil {
		return err
	}
	if s.Version.Less(s.Floor) {
		return fmt.Errorf("the crypto suite floor %s is above its version %s; lower the floor", s.Floor, s.Version)
	}
	if s.Transit.MinTLS != "1.3" {
		return errors.New("the crypto suite minTls must be 1.3")
	}
	return nil
}

func (s *Suite) validateJobs(registered func(name string) bool) error {
	for _, j := range Jobs() {
		names := s.Algorithms(j)
		if len(names) == 0 {
			return fmt.Errorf("the crypto suite is missing the %s job; name its algorithm", j)
		}
		for _, name := range names {
			if !registered(name) {
				return unregistered(j, name)
			}
		}
	}
	if s.Spare != nil && !registered(*s.Spare) {
		return unregistered(JobSignLongLived, *s.Spare)
	}
	return nil
}

func (s *Suite) validateOld(registered func(name string) bool) error {
	for _, entry := range s.StillAccepted {
		if !registered(entry.Algorithm) {
			return unregistered(entry.Job, entry.Algorithm)
		}
	}
	return nil
}

// Production reports whether name is an algorithm of the release build. The test-only swap-drill driver is never
// one of them.
func Production(name string) bool {
	switch name {
	case "ecdsa-p256-sha256", "ml-dsa-65", "aes-256-gcm", "aes-256-gcm-untagged",
		"hmac-sha256", "hkdf-sha256", "sha256", "x25519-mlkem768":
		return true
	}
	return false
}

// load parses and checks the embedded suite once.
//
//nolint:gochecknoglobals // the suite is parsed once per process
var load = sync.OnceValues(func() (*Suite, error) {
	s, err := Parse(suiteFile)
	if err == nil {
		err = s.Validate(time.Now(), Production)
	}
	if err != nil {
		return nil, err
	}
	return s, nil
})

// Load returns the embedded suite, parsed and checked once against the release build's algorithms and today's date.
// It never panics; a bad suite comes back as an error for start-up to refuse.
func Load() (*Suite, error) { return load() }

// VendorScheme is one entry of vendor-schemes.json: an algorithm a vendor or a fixed protocol chooses, not Baori.
type VendorScheme struct {
	Name      string   `json:"name"`
	Algorithm string   `json:"algorithm"`
	Reason    string   `json:"reason"`
	Kind      string   `json:"kind"`
	Files     []string `json:"files"`
}

// Vendor returns the embedded vendor and protocol scheme list.
func Vendor() ([]VendorScheme, error) {
	var schemes []VendorScheme
	if err := json.Unmarshal(vendorFile, &schemes); err != nil {
		return nil, fmt.Errorf("the vendor scheme list is not valid JSON: %w", err)
	}
	for _, scheme := range schemes {
		if scheme.Reason == "" {
			return nil, fmt.Errorf("the vendor scheme %s has no reason; add one", scheme.Name)
		}
	}
	return schemes, nil
}
