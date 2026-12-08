// Package stricter applies the customer's crypto setting (FR-57, D179). The compiler checks the defineConfig crypto
// setting and writes only stricter values into the compiled plan; the guard reads them here and applies each one only
// when it is stricter than the shipped suite: a higher floor for version agreement, shorter key change periods and
// two locks on request signatures. A weaker value is refused with one sentence naming the line and the allowed
// values, worded as the Node check words it, so a hand-edited plan can never weaken the suite.
package stricter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// ErrWeaker is the sentinel every refusal wraps.
var ErrWeaker = errors.New("the crypto setting is weaker than the suite")

// Refusal is one refused line of the setting: the line, one sentence, and the values that are allowed.
type Refusal struct {
	Path     string
	Sentence string
	Allowed  string
}

// Error is the sentence and the allowed values.
func (r *Refusal) Error() string { return fmt.Sprintf("%s Allowed: %s.", r.Sentence, r.Allowed) }

// Unwrap gives ErrWeaker.
func (r *Refusal) Unwrap() error { return ErrWeaker }

// Setting is the compiled stricter setting. A nil Floor and zero durations mean the suite's own values;
// RequestLocks is 1 or 2.
type Setting struct {
	Floor                *suite.Version
	RequestLocks         int
	ServerKey, MemoryKey time.Duration
}

// planCrypto is the plan.json crypto object ($defs/cryptoSetting).
type planCrypto struct {
	Floor        *string `json:"floor"`
	RequestLocks *int    `json:"requestLocks"`
	Rotation     *struct {
		ServerKey *string `json:"serverKey"`
		MemoryKey *string `json:"memoryKey"`
	} `json:"rotation"`
}

var periodPattern = regexp.MustCompile(`^([1-9]\d{0,3})d$`)

func refuse(path, sentence, allowed string) error {
	return &Refusal{Path: "crypto." + path, Sentence: sentence, Allowed: allowed}
}

// FromPlan reads the compiled plan's crypto object. Empty or null raw means no setting: it returns nil and Apply
// keeps the suite's values. Any value weaker than s is refused with one sentence.
func FromPlan(raw json.RawMessage, s *suite.Suite) (*Setting, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil //nolint:nilnil // no setting is the suite's own values
	}
	var given planCrypto
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&given); err != nil {
		return nil, refuse("", "The crypto setting in the compiled plan is not the crypto setting shape.",
			"floor, requestLocks, rotation")
	}
	st := &Setting{RequestLocks: 1}
	var err error
	if st.Floor, err = floorOf(given.Floor, s); err != nil {
		return nil, err
	}
	if given.RequestLocks != nil {
		if *given.RequestLocks != 1 && *given.RequestLocks != 2 {
			return nil, refuse("requestLocks",
				fmt.Sprintf("The crypto requestLocks %d must be 1 or 2.", *given.RequestLocks), "1 or 2")
		}
		st.RequestLocks = *given.RequestLocks
	}
	if given.Rotation != nil {
		if err := rotationOf(st, given.Rotation.ServerKey, given.Rotation.MemoryKey, s); err != nil {
			return nil, err
		}
	}
	return st, nil
}

func rotationOf(st *Setting, serverKey, memoryKey *string, s *suite.Suite) error {
	var err error
	if st.ServerKey, err = periodOf("serverKey", serverKey, s.Rotation.ServerKey); err != nil {
		return err
	}
	st.MemoryKey, err = periodOf("memoryKey", memoryKey, s.Rotation.MemoryKey)
	return err
}

func floorOf(given *string, s *suite.Suite) (*suite.Version, error) {
	if given == nil {
		return nil, nil //nolint:nilnil // no floor line keeps the release floor
	}
	low, high := s.Floor.String(), s.Version.String()
	allowed := low + " up to " + high
	v, err := suite.ParseVersion(*given)
	if err != nil {
		return nil, refuse("floor", "The crypto floor must be a version such as "+low+".", allowed)
	}
	if v.Less(s.Floor) {
		return nil, refuse("floor",
			fmt.Sprintf("The crypto floor %s is lower than the release floor %s.", *given, low), allowed)
	}
	if s.Version.Less(v) {
		return nil, refuse("floor", fmt.Sprintf("The crypto floor %s is above this release %s.", *given, high), allowed)
	}
	return &v, nil
}

func days(d time.Duration) string { return strconv.Itoa(int(d/(24*time.Hour))) + "d" }

func periodOf(name string, given *string, limit time.Duration) (time.Duration, error) {
	if given == nil {
		return 0, nil
	}
	path, allowed := "rotation."+name, days(limit)+" or shorter"
	found := periodPattern.FindStringSubmatch(*given)
	if found == nil {
		return 0, refuse(path,
			fmt.Sprintf("The crypto %s change period must be days, such as %s.", name, days(limit)), allowed)
	}
	n, _ := strconv.Atoi(found[1])
	period := time.Duration(n) * 24 * time.Hour
	if period > limit {
		return 0, refuse(path,
			fmt.Sprintf("The crypto %s period %s is longer than %s.", name, *given, days(limit)), allowed)
	}
	return period, nil
}

// Apply returns a copy of s with every stricter value of st applied: the higher floor and the shorter key change
// periods. A value that is not stricter is ignored, so Apply never weakens s. The request lock count is not a suite
// field; RequestAlgorithms and SignRequest read it from st.
func Apply(s *suite.Suite, st *Setting) *suite.Suite {
	out := *s
	out.Signing.LongLived = append([]string(nil), s.Signing.LongLived...)
	out.StillAccepted = append([]suite.Accepted(nil), s.StillAccepted...)
	if s.Spare != nil {
		spare := *s.Spare
		out.Spare = &spare
	}
	if st == nil {
		return &out
	}
	if st.Floor != nil && out.Floor.Less(*st.Floor) && !s.Version.Less(*st.Floor) {
		out.Floor = *st.Floor
	}
	if st.ServerKey > 0 && st.ServerKey < out.Rotation.ServerKey {
		out.Rotation.ServerKey = st.ServerKey
	}
	if st.MemoryKey > 0 && st.MemoryKey < out.Rotation.MemoryKey {
		out.Rotation.MemoryKey = st.MemoryKey
	}
	return &out
}

// TwoRequestLocks reports whether request signatures carry two locks under st.
func TwoRequestLocks(st *Setting) bool { return st != nil && st.RequestLocks == 2 }

// RequestAlgorithms gives the algorithms a request signature carries, one per lock: the suite's request algorithm,
// and with two request locks also the long-lived lock that is not it (the post-quantum one).
func RequestAlgorithms(s *suite.Suite, st *Setting) []string {
	out := []string{s.Signing.Request}
	if !TwoRequestLocks(st) {
		return out
	}
	for _, alg := range s.Signing.LongLived {
		if alg != s.Signing.Request {
			return append(out, alg)
		}
	}
	return out
}

// SignRequest signs a per-request message with one lock per algorithm of RequestAlgorithms(s, st), taking for each
// lock the key of that algorithm from keys. The first lock is the signing.request job; the second, under two
// request locks, is the signing.longLived job of its algorithm. A missing key is refused naming the algorithm.
func SignRequest(s *suite.Suite, st *Setting, keys []cryptojob.PrivateKey, msg []byte) ([]cryptojob.Signature, error) {
	algs := RequestAlgorithms(s, st)
	out := make([]cryptojob.Signature, 0, len(algs))
	for i, alg := range algs {
		k := keyOf(keys, alg)
		if k == nil {
			return nil, &cryptojob.Refusal{
				Job:    suite.JobSignRequest,
				Reason: fmt.Sprintf("no %s key is given for lock %d of %d request locks; add the key", alg, i+1, len(algs)),
				Err:    cryptojob.ErrKeyNotFound,
			}
		}
		job := suite.JobSignRequest
		if i > 0 {
			job = suite.JobSignLongLived
		}
		sig, err := cryptojob.Sign(job, k, msg)
		if err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
	return out, nil
}

func keyOf(keys []cryptojob.PrivateKey, alg string) cryptojob.PrivateKey {
	for _, k := range keys {
		if k != nil && k.Algorithm() == alg {
			return k
		}
	}
	return nil
}
