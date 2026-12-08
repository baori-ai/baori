package twolock_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

const oddKey = "k1:odd"

const releaseType = "application/vnd.baori.release.v1+json"

func today() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) }

func generation(t *testing.T, id string) twolock.Generation {
	t.Helper()
	g, err := twolock.NewGeneration(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func algOf(t *testing.T, keys twolock.Keys, s cryptojob.Signature) string {
	t.Helper()
	k, ok := keys.ByID(s.KeyID)
	if !ok {
		t.Fatalf("signature names unknown key %s", s.KeyID)
	}
	return k.Algorithm
}

// @obligation AC-20
// TestAC20SignAddsOneSignaturePerSuiteLockEachNamingItsKey proves a generation signs with both an ECDSA P-256 and
// an ML-DSA-65 signature, in suite order, each naming its key id.
func TestAC20SignAddsOneSignaturePerSuiteLockEachNamingItsKey(t *testing.T) {
	g := generation(t, "g1")
	keys := g.Public(today().Add(-time.Hour))
	sigs, err := twolock.Sign(g, []byte("msg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sigs) != 2 || algOf(t, keys, sigs[0]) != cryptojob.AlgECDSAP256 || algOf(t, keys, sigs[1]) !=
		cryptojob.AlgMLDSA65 {
		t.Fatalf("signatures %v, want one ecdsa-p256-sha256 and one ml-dsa-65", sigs)
	}
	for _, s := range sigs {
		if s.KeyID != g.Keys[0].ID() && s.KeyID != g.Keys[1].ID() {
			t.Fatalf("signature names %s, not a key of the generation", s.KeyID)
		}
	}
	if got := twolock.Required(); len(got) != 2 {
		t.Fatalf("required locks %v", got)
	}
}

// @obligation AC-20
// TestAC20SignRefusesAGenerationThatIsNotWhole refuses a generation missing a lock, with two of one lock, a key of
// another generation or of an algorithm the suite does not sign long-lived documents with.
func TestAC20SignRefusesAGenerationThatIsNotWhole(t *testing.T) {
	g, other := generation(t, "g1"), generation(t, "g2")
	request, _, err := cryptojob.NewSigningKey(suite.JobSignRequest, cryptojob.AlgECDSAP256, "g1", nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]twolock.Generation{
		"missing ml-dsa":       {ID: "g1", Keys: g.Keys[:1]},
		"two ecdsa":            {ID: "g1", Keys: []cryptojob.PrivateKey{g.Keys[0], request, g.Keys[1]}},
		"another generation":   {ID: "g1", Keys: []cryptojob.PrivateKey{g.Keys[0], other.Keys[1]}},
		"a nil key":            {ID: "g1", Keys: []cryptojob.PrivateKey{g.Keys[0], nil}},
		"no keys":              {ID: "g1"},
		"a mislabelled set id": {ID: "g9", Keys: g.Keys},
	}
	for name, c := range cases {
		if _, err := twolock.Sign(c, []byte("msg")); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("no randomness") }

// TestNewGenerationRefusesWhenNoKeyCanBeMade passes the key job's refusal through.
func TestNewGenerationRefusesWhenNoKeyCanBeMade(t *testing.T) {
	if _, err := twolock.NewGeneration("g1", failing{}); err == nil {
		t.Fatal("made a generation with no randomness")
	}
}

// @obligation AC-21
// TestAC21BothValidSignaturesPassAndNameTheGeneration passes a generation whose two signatures verify.
func TestAC21BothValidSignaturesPassAndNameTheGeneration(t *testing.T) {
	g := generation(t, "g1")
	envelope, err := twolock.SignEnvelope(g, releaseType, []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	payload, got, err := twolock.OpenEnvelope(g.Public(today().Add(-time.Hour)), envelope, releaseType, today())
	if err != nil || got != "g1" || string(payload) != `{"a":1}` {
		t.Fatalf("gave %q %q %v", payload, got, err)
	}
	if _, _, err := twolock.OpenEnvelope(g.Public(today().Add(time.Hour)), envelope, releaseType, today()); err == nil {
		t.Fatal("a generation not yet valid passed")
	}
	if _, _, err := twolock.OpenEnvelope(g.Public(today()), envelope, "application/other", today()); err == nil {
		t.Fatal("another payload type passed")
	}
}

// @obligation AC-22
// TestAC22RemovedMLDSAWithAnECDSAOnlyLabelIsRefused drops the ML-DSA signature and labels the payload as needing
// only ECDSA: the required locks come from the suite, so it is refused.
func TestAC22RemovedMLDSAWithAnECDSAOnlyLabelIsRefused(t *testing.T) {
	g := generation(t, "g1")
	msg := twolock.PAE(releaseType, []byte(`{"requires":"ecdsa-p256-sha256"}`))
	sigs, err := twolock.Sign(g, msg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = twolock.Verify(g.Public(today().Add(-time.Hour)), msg, sigs[:1], today())
	if !errors.Is(err, cryptojob.ErrBadSignature) {
		t.Fatalf("the ECDSA-only envelope gave %v", err)
	}
}

// @obligation AC-23
// TestAC23TwoGenerationsWithOneValidSignatureEachAreRefused mixes one lock of each of two generations.
func TestAC23TwoGenerationsWithOneValidSignatureEachAreRefused(t *testing.T) {
	g1, g2 := generation(t, "g1"), generation(t, "g2")
	keys := g1.Public(today().Add(-48 * time.Hour))
	for id, k := range g2.Public(today().Add(-time.Hour)) {
		keys[id] = k
	}
	msg := []byte("msg")
	s1, _ := twolock.Sign(g1, msg)
	s2, _ := twolock.Sign(g2, msg)
	if _, err := twolock.Verify(keys, msg, []cryptojob.Signature{s1[0], s2[1]}, today()); err == nil {
		t.Fatal("one lock of each generation passed")
	}
	broken := append([]byte(nil), s2[1].Value...)
	broken[10] ^= 1
	if _, err := twolock.Verify(keys, msg, []cryptojob.Signature{
		s2[0],
		{KeyID: s2[1].KeyID, Value: broken},
		s1[0],
	}, today()); err == nil {
		t.Fatal("a broken lock beside another generation's half passed")
	}
	if _, err := twolock.Verify(keys, msg, []cryptojob.Signature{s2[0], s2[0], s2[1]}, today()); err == nil {
		t.Fatal("a duplicate lock passed")
	}
	got, err := twolock.Verify(keys, msg, append(s1, s2...), today())
	if err != nil || got != "g2" {
		t.Fatalf("two whole generations gave %q %v, want the newest", got, err)
	}
	got, err = twolock.Verify(keys, msg, append(s1, s2[0]), today())
	if err != nil || got != "g1" {
		t.Fatalf("the previous whole generation gave %q %v", got, err)
	}
}

// @obligation AC-24
// TestAC24AKeyOfAnUnknownAlgorithmRefusesTheEnvelope refuses a whole envelope when one signature names a key whose
// algorithm the suite does not know, even beside a whole generation.
func TestAC24AKeyOfAnUnknownAlgorithmRefusesTheEnvelope(t *testing.T) {
	g := generation(t, "g1")
	keys := g.Public(today().Add(-time.Hour))
	keys[oddKey] = cryptojob.PublicKey{ID: oddKey, Algorithm: "ed25519", Generation: "g1", Bytes: []byte{1}}
	msg := []byte("msg")
	sigs, _ := twolock.Sign(g, msg)
	_, err := twolock.Verify(keys, msg, append(sigs, cryptojob.Signature{KeyID: oddKey, Value: []byte{1}}), today())
	if !errors.Is(err, cryptojob.ErrUnknownAlgorithm) {
		t.Fatalf("an unknown algorithm gave %v", err)
	}
}

type vectors struct {
	Keys  []twolock.KeyRecord `json:"keys"`
	Cases []struct {
		Name       string           `json:"name"`
		Want       string           `json:"want"`
		Generation string           `json:"generation"`
		Covers     string           `json:"covers"`
		Now        time.Time        `json:"now"`
		Envelope   twolock.Envelope `json:"envelope"`
	} `json:"cases"`
}

// readVectors reads the shared two-lock vectors and their key records.
func readVectors(t *testing.T) (twolock.Keys, vectors) {
	t.Helper()
	data, err := os.ReadFile("../../../../packages/contract/conformance/signing/two-locks/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	keys, err := twolock.KeysOf(v.Keys)
	if err != nil || len(v.Cases) == 0 {
		t.Fatalf("the vectors hold %d cases and keys that read as %v", len(v.Cases), err)
	}
	return keys, v
}

// @obligation AC-21 AC-22 AC-23 AC-24
// TestAC21AC22AC23AC24TheSharedTwoLockVectorsGiveEveryVerdict runs the two-lock conformance vectors Node shares.
func TestAC21AC22AC23AC24TheSharedTwoLockVectorsGiveEveryVerdict(t *testing.T) {
	keys, v := readVectors(t)
	for _, c := range v.Cases {
		raw, _ := json.Marshal(c.Envelope)
		_, got, err := twolock.OpenEnvelope(keys, raw, c.Envelope.PayloadType, c.Now)
		switch {
		case c.Want == "pass" && (err != nil || got != c.Generation):
			t.Errorf("%s (%s): gave %q %v, want %s", c.Name, c.Covers, got, err, c.Generation)
		case c.Want != "pass" && err == nil:
			t.Errorf("%s (%s): passed as %q, want refused", c.Name, c.Covers, got)
		}
	}
}

// TestKeyRecordsRoundTripAndRefuseBadOnes reads records back and refuses a wrong kid, a duplicate, bad base64, a
// missing generation, bad dates and a known algorithm whose key does not parse.
func TestKeyRecordsRoundTripAndRefuseBadOnes(t *testing.T) {
	g := generation(t, "g1")
	records := g.Records(today())
	to := today().Add(time.Hour).Format(time.RFC3339)
	records[0].ValidTo = &to
	raw, _ := json.Marshal(records)
	keys, err := twolock.ParseRecords(raw)
	if err != nil || len(keys) != 2 || keys[g.Keys[0].ID()].ValidTo == nil {
		t.Fatalf("round trip gave %v %v", keys, err)
	}
	if back := twolock.RecordOf(keys[g.Keys[0].ID()]); back.ValidTo == nil || *back.ValidTo != to {
		t.Fatalf("record of a retired key lost its validTo: %+v", back)
	}
}

// TestBadKeyRecordsAreRefused refuses a wrong kid, a duplicate, bad base64, a missing generation, bad dates, a known
// algorithm whose key does not parse and a file that is not a list of records.
func TestBadKeyRecordsAreRefused(t *testing.T) {
	g := generation(t, "g1")
	bad := "not a date"
	mutations := map[string]func(*twolock.KeyRecord){
		"wrong kid":     func(r *twolock.KeyRecord) { r.KID = "k1:00" },
		"bad base64":    func(r *twolock.KeyRecord) { r.Pub = "!!" },
		"no generation": func(r *twolock.KeyRecord) { r.Generation = "" },
		"bad from":      func(r *twolock.KeyRecord) { r.ValidFrom = bad },
		"bad to":        func(r *twolock.KeyRecord) { r.ValidTo = &bad },
		"not a key":     func(r *twolock.KeyRecord) { r.Pub = base64.RawURLEncoding.EncodeToString([]byte("x")) },
	}
	for name, mutate := range mutations {
		r := g.Records(today())
		mutate(&r[0])
		if _, err := twolock.KeysOf(r); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	if _, err := twolock.KeysOf(append(g.Records(today()), g.Records(today())[0])); err == nil {
		t.Error("a key named twice read")
	}
	for _, junk := range []string{"{", "[]"} {
		if _, err := twolock.ParseRecords([]byte(junk)); err == nil {
			t.Errorf("%s read", junk)
		}
	}
}

// TestEnvelopeRefusesBadShapes refuses envelopes that are not JSON, have a bad payload, too many or bad signatures,
// or no payload type to sign under.
func TestEnvelopeRefusesBadShapes(t *testing.T) {
	g := generation(t, "g1")
	keys := g.Public(today().Add(-time.Hour))
	if _, err := twolock.SignEnvelope(g, "", nil); err == nil {
		t.Fatal("signed with no payload type")
	}
	if _, err := twolock.SignEnvelope(twolock.Generation{ID: "x"}, releaseType, nil); err == nil {
		t.Fatal("signed with no keys")
	}
	many := make([]twolock.WireSignature, 9)
	for i := range many {
		many[i] = twolock.WireSignature{KeyID: "k", Sig: "AA=="}
	}
	envelopes := []any{
		"{",
		twolock.Envelope{PayloadType: releaseType, Payload: "!!"},
		twolock.Envelope{PayloadType: releaseType, Payload: "", Signatures: many},
		twolock.Envelope{PayloadType: releaseType, Payload: "", Signatures: []twolock.WireSignature{{Sig: "!"}}},
	}
	for i, e := range envelopes {
		raw, ok := e.(string)
		if !ok {
			b, _ := json.Marshal(e)
			raw = string(b)
		}
		if _, _, err := twolock.OpenEnvelope(keys, []byte(raw), releaseType, today()); err == nil {
			t.Errorf("envelope %d opened", i)
		}
	}
	if len(twolock.ToWire(nil)) != 0 {
		t.Error("no signatures wrote some")
	}
}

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

const (
	imageRepo   = "registry.example/baori/runtime"
	imageDigest = "sha256:" + "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
)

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
