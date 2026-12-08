package stricter_test

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/stricter"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

const day = 24 * time.Hour

// older is the shipped suite with an older release floor, so a higher customer floor has room.
func older(t *testing.T) *suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := stricter.Apply(s, nil)
	c.Floor = suite.Version{Year: 2026, Month: 6}
	return c
}

//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC58TheCompiledStricterSettingRaisesTheFloorShortensRotationAndAddsARequestLock(t *testing.T) {
	s := older(t)
	st, err := stricter.FromPlan(json.RawMessage(
		`{"floor":"2026.9","requestLocks":2,"rotation":{"serverKey":"30d","memoryKey":"180d"}}`), s)
	if err != nil {
		t.Fatal(err)
	}
	applied := stricter.Apply(s, st)
	if applied.Floor != (suite.Version{Year: 2026, Month: 9}) {
		t.Fatalf("AC-58 version agreement floor is %s, want 2026.9", applied.Floor)
	}
	if applied.Rotation.ServerKey != 30*day || applied.Rotation.MemoryKey != 180*day {
		t.Fatalf("AC-58 rotation is %v/%v, want 30d/180d", applied.Rotation.ServerKey, applied.Rotation.MemoryKey)
	}
	if s.Floor != (suite.Version{Year: 2026, Month: 6}) || s.Rotation.ServerKey != 90*day {
		t.Fatal("AC-58 Apply changed the suite it was given; it must return a copy")
	}
	algs := stricter.RequestAlgorithms(applied, st)
	if strings.Join(algs, "+") != "ecdsa-p256-sha256+ml-dsa-65" {
		t.Fatalf("AC-58 request signatures carry %v, want two locks", algs)
	}
	keys := make([]cryptojob.PrivateKey, 0, 2)
	for _, k := range []struct {
		job suite.Job
		alg string
	}{{suite.JobSignRequest, cryptojob.AlgECDSAP256}, {suite.JobSignLongLived, cryptojob.AlgMLDSA65}} {
		key, _, err := cryptojob.NewSigningKey(k.job, k.alg, "g1", rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key)
	}
	msg := []byte("POST /v1/requests")
	sigs, err := stricter.SignRequest(applied, st, keys, msg)
	if err != nil || len(sigs) != 2 {
		t.Fatalf("AC-58 a request signature has %d locks (%v), want 2", len(sigs), err)
	}
	if err := cryptojob.VerifyRequest(keys[0].Public(), msg, sigs[0]); err != nil {
		t.Fatalf("AC-58 the first request lock does not verify: %v", err)
	}
	if err := cryptojob.Verify(suite.JobSignLongLived, keys[1].Public(), msg, sigs[1]); err != nil {
		t.Fatalf("AC-58 the second request lock does not verify: %v", err)
	}
	if _, err := stricter.SignRequest(applied, st, keys[:1], msg); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("AC-58 a missing second key gave %v, want ErrKeyNotFound", err)
	}
	one, err := stricter.SignRequest(applied, nil, keys, msg)
	if err != nil || len(one) != 1 {
		t.Fatalf("AC-58 with no setting a request has %d locks (%v), want 1", len(one), err)
	}
}

func TestAC58AWeakerSettingIsRefusedInOneSentenceLikeTheNodeCheck(t *testing.T) {
	s := older(t)
	for raw, want := range map[string]string{
		`{"floor":"2026.1"}`:                    "The crypto floor 2026.1 is lower than the release floor 2026.6.",
		`{"floor":"2027.1"}`:                    "The crypto floor 2027.1 is above this release 2026.12.",
		`{"floor":"soon"}`:                      "The crypto floor must be a version such as 2026.6.",
		`{"requestLocks":3}`:                    "The crypto requestLocks 3 must be 1 or 2.",
		`{"rotation":{"serverKey":"120d"}}`:     "The crypto serverKey period 120d is longer than 90d.",
		`{"rotation":{"memoryKey":"400d"}}`:     "The crypto memoryKey period 400d is longer than 365d.",
		`{"rotation":{"serverKey":"2w"}}`:       "The crypto serverKey change period must be days, such as 90d.",
		`{"stillAccepted":[{"job":"sealing"}]}`: "The crypto setting in the compiled plan is not the crypto setting shape.",
	} {
		_, err := stricter.FromPlan(json.RawMessage(raw), s)
		var refusal *stricter.Refusal
		if !errors.As(err, &refusal) || !errors.Is(err, stricter.ErrWeaker) || refusal.Sentence != want {
			t.Fatalf("AC-58 %s gave %v, want %q", raw, err, want)
		}
		if !strings.HasPrefix(refusal.Path, "crypto.") || !strings.Contains(err.Error(), refusal.Allowed) {
			t.Fatalf("AC-58 %s refusal %+v does not name the line and the allowed values", raw, refusal)
		}
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestAC58NoSettingKeepsTheSuiteAndApplyNeverWeakens(t *testing.T) {
	s := older(t)
	for _, raw := range []string{"", " null ", "{}"} {
		st, err := stricter.FromPlan(json.RawMessage(raw), s)
		if err != nil {
			t.Fatalf("AC-58 %q gave %v", raw, err)
		}
		applied := stricter.Apply(s, st)
		if applied.Floor != s.Floor || applied.Rotation != s.Rotation || stricter.TwoRequestLocks(st) {
			t.Fatalf("AC-58 %q changed the suite", raw)
		}
	}
	low, high := suite.Version{Year: 2026, Month: 1}, suite.Version{Year: 2030, Month: 1}
	for _, st := range []*stricter.Setting{
		{Floor: &low, RequestLocks: 1, ServerKey: 200 * day, MemoryKey: 400 * day},
		{Floor: &high},
	} {
		applied := stricter.Apply(s, st)
		if applied.Floor != s.Floor || applied.Rotation != s.Rotation {
			t.Fatalf("AC-58 Apply took a value that is not stricter: %+v", applied)
		}
	}
	st, err := stricter.FromPlan(json.RawMessage(`{"requestLocks":1,"rotation":{"serverKey":"90d"}}`), s)
	if err != nil || st.RequestLocks != 1 || st.ServerKey != 90*day || st.Floor != nil {
		t.Fatalf("AC-58 the suite's own values gave %+v (%v)", st, err)
	}
	spare := "ml-dsa-65"
	s.Spare = &spare
	if copied := stricter.Apply(s, nil); copied.Spare == s.Spare || *copied.Spare != spare {
		t.Fatal("AC-58 Apply shares the spare with the suite it was given")
	}
	one := *s
	one.Signing.LongLived = []string{one.Signing.Request}
	if algs := stricter.RequestAlgorithms(&one, &stricter.Setting{RequestLocks: 2}); len(algs) != 1 {
		t.Fatalf("AC-58 a suite with no second lock gave %v", algs)
	}
}

func TestAC58ARequestLockTheSuiteRefusesIsReturned(t *testing.T) {
	s := older(t)
	wrong := *s
	wrong.Signing.LongLived = []string{"ecdsa-p256-sha256", "ecdsa-p256-sha256-other"}
	key, _, err := cryptojob.NewSigningKey(suite.JobSignRequest, cryptojob.AlgECDSAP256, "g1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other := renamed{key, "ecdsa-p256-sha256-other"}
	_, err = stricter.SignRequest(&wrong, &stricter.Setting{RequestLocks: 2}, []cryptojob.PrivateKey{key, other}, nil)
	if err == nil {
		t.Fatal("AC-58 a lock the suite does not sign with was signed")
	}
}

type renamed struct {
	cryptojob.PrivateKey
	alg string
}

func (r renamed) Algorithm() string { return r.alg }
