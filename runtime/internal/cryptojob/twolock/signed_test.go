package twolock_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

const (
	imageRepo   = "registry.example/baori/runtime"
	imageDigest = "sha256:" + "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
)

// @obligation AC-20 AC-22
// TestAC20LicencesCarryBothLocksAndOneLockIsRefused proves the licence signer adds an ECDSA P-256 and an ML-DSA-65
// signature, the licence check passes them, and refuses a licence carrying only its ECDSA lock or a key file
// without the generation's other lock.
func TestAC20LicencesCarryBothLocksAndOneLockIsRefused(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	at := time.Now().UTC()
	envelope := kit.Sign(t, kit.Licence(at, licence.AccountOpen))
	var env twolock.Envelope
	if err := json.Unmarshal(envelope, &env); err != nil {
		t.Fatal(err)
	}
	keys := kit.Keys(t)
	entry := keys.Keys[licence.Momo]
	if len(env.Signatures) != 2 || entry.Scheme != cryptojob.AlgECDSAP256 || len(entry.Locks) != 1 ||
		entry.Locks[0].Alg != cryptojob.AlgMLDSA65 || env.Signatures[1].KeyID != entry.Locks[0].KID {
		t.Fatalf("the licence carries %v under %+v", env.Signatures, entry)
	}
	if got := licence.Verify(keys, licence.Momo, envelope, at); !got.Run {
		t.Fatalf("both locks gave %+v", got)
	}
	one := env
	one.Signatures = env.Signatures[:1]
	raw, _ := json.Marshal(one)
	if got := licence.Verify(keys, licence.Momo, raw, at); got.Run || got.Reason != licence.ReasonUnsigned {
		t.Fatalf("one lock gave %+v", got)
	}
}

// @obligation AC-20
// TestAC20ALicenceKeyThatIsNotOneWholeGenerationIsUnset refuses a key file whose entry lacks the other lock, names
// a lock of another generation, a lock that does not read, the first lock twice or a first lock that does not read.
func TestAC20ALicenceKeyThatIsNotOneWholeGenerationIsUnset(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	at := time.Now().UTC()
	envelope := kit.Sign(t, kit.Licence(at, licence.AccountOpen))
	other := licencetest.New(t, licence.Momo).Keys(t).Keys[licence.Momo]
	for name, mutate := range map[string]func(*licence.KeyEntry){
		"no other lock":           func(e *licence.KeyEntry) { e.Locks = nil },
		"a lock of another set":   func(e *licence.KeyEntry) { e.Locks[0].Generation = "another" },
		"a lock that is not read": func(e *licence.KeyEntry) { e.Locks[0].Pub = "!!" },
		"the first lock twice": func(e *licence.KeyEntry) {
			first, _ := cryptojob.ParsePublic(e.Scheme, mustDecode(t, e.PublicKey), e.KeyID)
			e.Locks = append(e.Locks, twolock.RecordOf(first))
		},
		"a first lock that is not base64": func(e *licence.KeyEntry) { e.PublicKey = "!!" },
		"another generation's lock":       func(e *licence.KeyEntry) { e.Locks = other.Locks },
	} {
		keys := kit.Keys(t)
		e := keys.Keys[licence.Momo]
		mutate(&e)
		keys.Keys[licence.Momo] = e
		if got := licence.Verify(keys, licence.Momo, envelope, at); got.Run {
			t.Errorf("%s: ran", name)
		}
	}
}

func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// imagePayload is a cosign simple-signing payload for imageDigest naming reference.
func imagePayload(t *testing.T, reference string) []byte {
	t.Helper()
	doc := map[string]any{"critical": map[string]any{
		"identity": map[string]string{"docker-reference": reference},
		"image":    map[string]string{"docker-manifest-digest": imageDigest},
		"type":     imagesig.SimpleSigningType,
	}}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// @obligation AC-20
// TestAC20BaoriImageSignaturesCarryBothLocks proves an image Baori makes is signed with an ECDSA P-256 and an
// ML-DSA-65 signature, each naming its key id, and that the pair passes the image check.
func TestAC20BaoriImageSignaturesCarryBothLocks(t *testing.T) {
	g := generation(t, "release-1")
	keys := g.Public(today().Add(-time.Hour))
	payload := imagePayload(t, imageRepo+":v1")
	locks, err := imagesig.SignLocks(g, payload)
	if err != nil {
		t.Fatal(err)
	}
	algs := map[string]bool{}
	for _, l := range locks {
		k, ok := keys.ByID(cryptojob.KeyID(l.KeyID))
		if !ok {
			t.Fatalf("lock names %s, not a release key", l.KeyID)
		}
		algs[k.Algorithm] = true
	}
	if len(locks) != 2 || !algs[cryptojob.AlgECDSAP256] || !algs[cryptojob.AlgMLDSA65] {
		t.Fatalf("locks %v, want one ecdsa-p256-sha256 and one ml-dsa-65", algs)
	}
	got, err := imagesig.CheckLocks(keys, imageRepo, imageDigest, payload, locks, today())
	if err != nil || got != "release-1" {
		t.Fatalf("both locks gave %q %v (AC-21)", got, err)
	}
	if _, err := imagesig.SignLocks(twolock.Generation{ID: "none"}, payload); err == nil {
		t.Fatal("a generation with no keys signed")
	}
}

// @obligation AC-22 AC-23 AC-24
// TestAC22AC23AC24TheImageCheckRefusesAnythingButBothLocksOfOneGeneration refuses one lock (whatever the payload
// says it needs), one lock of each of two generations, and a lock of an unknown algorithm.
func TestAC22AC23AC24TheImageCheckRefusesAnythingButBothLocksOfOneGeneration(t *testing.T) {
	g1, g2 := generation(t, "release-1"), generation(t, "release-2")
	keys := g1.Public(today().Add(-48 * time.Hour))
	for id, k := range g2.Public(today().Add(-time.Hour)) {
		keys[id] = k
	}
	keys[oddKey] = cryptojob.PublicKey{ID: oddKey, Algorithm: "ed25519", Generation: "release-2", Bytes: []byte{1}}
	payload := imagePayload(t, "")
	l1, _ := imagesig.SignLocks(g1, payload)
	l2, _ := imagesig.SignLocks(g2, payload)
	cases := map[string]struct {
		locks []twolock.WireSignature
		want  error
	}{
		"AC-22 ecdsa only":                    {l2[:1], imagesig.ErrWrongKey},
		"AC-23 one of each generation":        {[]twolock.WireSignature{l1[0], l2[1]}, imagesig.ErrWrongKey},
		"AC-24 an unknown algorithm":          {append(l2, twolock.WireSignature{KeyID: oddKey, Sig: "AQ=="}), nil},
		"no locks":                            {nil, imagesig.ErrUnsigned},
		"a lock that is not base64 signature": {[]twolock.WireSignature{{KeyID: "x", Sig: "!"}}, nil},
	}
	for name, c := range cases {
		_, err := imagesig.CheckLocks(keys, imageRepo, imageDigest, payload, c.locks, today())
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: gave %v", name, err)
		}
	}
	_, err := imagesig.CheckLocks(keys, imageRepo, imageDigest, payload, l1[:1], today())
	if !errors.Is(err, cryptojob.ErrBadSignature) {
		t.Errorf("one lock gave %v, want the two-lock refusal", err)
	}
	_, err = imagesig.CheckLocks(keys, imageRepo, imageDigest, payload,
		append(l2, twolock.WireSignature{KeyID: oddKey, Sig: "AQ=="}), today())
	if !errors.Is(err, cryptojob.ErrUnknownAlgorithm) {
		t.Errorf("an unknown algorithm gave %v", err)
	}
	if strings.Contains(err.Error(), "AQ==") {
		t.Error("a refusal carried signature bytes")
	}
}
