package passkey

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

// @obligation UE-24
// TestUE24AnEnrolledPasskeyPassesTheSeamContract proves the real verifier passes the shared PasskeyVerifier contract
// tests with a software ES256 authenticator: 32-byte bound challenges, one use, unregistered refused, two minutes.
func TestUE24AnEnrolledPasskeyPassesTheSeamContract(t *testing.T) {
	r := newRig(t)
	a := r.enroll()
	stranger := newAuthenticator(t)
	seamstest.PasskeyVerifier(t, r.v, seamstest.Passkey{
		Answer: a.assert, Unregistered: stranger.assert, Advance: r.clock.advance,
	})
}

func (r *rig) enroll() *authenticator { return r.enrol(personA) }

// @obligation UE-24
// TestUE24AValidAssertionGivesThePersonAndAuditsIt proves a valid ES256 assertion verifies, gives the policy person
// and writes one audit line with the person id and the result, never the credential.
func TestUE24AValidAssertionGivesThePersonAndAuditsIt(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	person, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA)))
	if err != nil || person != personA {
		t.Fatalf("got %q, %v, want %s", person, err, personA)
	}
	if !strings.Contains(r.log.String(), `"person":"`+personA+`"`) ||
		!strings.Contains(r.log.String(), `"result":"accepted"`) {
		t.Fatalf("got the audit %s, want the person and the result", r.log)
	}
}

// refusedAssertion enrols a person, bends one assertion and wants it refused with the code.
func refusedAssertion(t *testing.T, bend func(*rig, *authenticator, *seams.Assertion), want string) {
	t.Helper()
	r := newRig(t)
	a := r.enrol(personA)
	assertion := a.assert(r.challenge(seams.PurposeGoLive, digestA))
	bend(r, a, &assertion)
	_, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA, assertion)
	if !seamstest.IsCode(err, want) {
		t.Fatalf("got %v, want %s", err, want)
	}
}

// @obligation UE-24
// TestUE24AWrongOriginIsRefused proves an assertion made on another origin is refused.
func TestUE24AWrongOriginIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, a *authenticator, out *seams.Assertion) {
		a.origin = "https://evil.example.test"
		*out = a.assert(r.challenge(seams.PurposeGoLive, digestA))
	}, chain.CodePasskeyRefused)
}

// @obligation UE-24
// TestUE24AWrongRPIDIsRefused proves an assertion whose rpIdHash is of another host is refused.
func TestUE24AWrongRPIDIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, a *authenticator, out *seams.Assertion) {
		a.rpID = "example.test"
		*out = a.assert(r.challenge(seams.PurposeGoLive, digestA))
	}, chain.CodePasskeyRefused)
}

// @obligation UE-24
// TestUE24AMissingUserPresenceIsRefused proves an assertion without the UP flag is refused.
func TestUE24AMissingUserPresenceIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, a *authenticator, out *seams.Assertion) {
		a.flags = flagUV
		*out = a.assert(r.challenge(seams.PurposeGoLive, digestA))
	}, chain.CodePasskeyRefused)
}

// @obligation UE-24
// TestUE24AMissingUserVerificationIsRefused proves an assertion without the UV flag is refused.
func TestUE24AMissingUserVerificationIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, a *authenticator, out *seams.Assertion) {
		a.flags = flagUP
		*out = a.assert(r.challenge(seams.PurposeGoLive, digestA))
	}, chain.CodePasskeyRefused)
}

// @obligation UE-24
// TestUE24ACounterThatDoesNotRiseIsRefused proves an assertion whose sign counter is not above the last is refused.
func TestUE24ACounterThatDoesNotRiseIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, a *authenticator, out *seams.Assertion) {
		if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA, *out); err != nil {
			t.Fatal(err)
		}
		a.counter--
		*out = a.assert(r.challenge(seams.PurposeGoLive, digestA))
	}, chain.CodePasskeyRefused)
}

// @obligation UE-24
// TestUE24ASpentChallengeIsRefused proves a challenge answered once is passkey-challenge-spent the second time.
func TestUE24ASpentChallengeIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, _ *authenticator, out *seams.Assertion) {
		if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA, *out); err != nil {
			t.Fatal(err)
		}
	}, chain.CodePasskeyChallengeSpent)
}

// @obligation UE-24
// TestUE24AChallengeOlderThanTwoMinutesIsRefused proves an answer after two minutes is refused, and one at exactly
// two minutes is not.
func TestUE24AChallengeOlderThanTwoMinutesIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, _ *authenticator, _ *seams.Assertion) {
		r.clock.advance(ChallengeLife + time.Nanosecond)
	}, chain.CodePasskeyRefused)
	r := newRig(t)
	a := r.enrol(personA)
	c := r.challenge(seams.PurposeGoLive, digestA)
	r.clock.advance(ChallengeLife)
	if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA, a.assert(c)); err != nil {
		t.Fatalf("got %v at exactly two minutes, want it accepted", err)
	}
}

// @obligation UE-24
// TestUE24AnUnregisteredCredentialIsRefused proves a credential no person registered here, such as one from another
// server, is passkey-not-registered.
func TestUE24AnUnregisteredCredentialIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, _ *authenticator, out *seams.Assertion) {
		*out = newAuthenticator(t).assert(r.challenge(seams.PurposeGoLive, digestA))
	}, chain.CodePasskeyNotRegistered)
}

// @obligation UE-24
// TestUE24APersonOutsideThePolicyIsRefused proves the passkey of a person removed from the policy no longer reaches,
// while their record stays on disk.
func TestUE24APersonOutsideThePolicyIsRefused(t *testing.T) {
	refusedAssertion(t, func(r *rig, _ *authenticator, _ *seams.Assertion) {
		r.persons = []string{personB}
	}, chain.CodePasskeyRefused)
	r := newRig(t)
	a := r.enrol(personA)
	r.persons = []string{personB}
	_, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA)))
	if !errors.Is(err, ErrNotInPolicy) {
		t.Fatalf("got %v, want ErrNotInPolicy", err)
	}
	if _, err := os.Stat(filepath.Join(r.dir, folder, personA+".json")); err != nil {
		t.Fatalf("got %v, want the record kept", err)
	}
}

// @obligation UE-24
// TestUE24ABadSignatureOrShapeIsRefused proves a signature by another key, a clientDataJSON of another type, of
// another challenge or not JSON, and authenticator data with a key in it are each refused.
func TestUE24ABadSignatureOrShapeIsRefused(t *testing.T) {
	bends := map[string]func(*rig, *authenticator, *seams.Assertion){
		"another key": func(_ *rig, _ *authenticator, out *seams.Assertion) {
			out.Signature = newAuthenticator(t).assert(seams.Challenge{}).Signature
		},
		"another type": func(r *rig, a *authenticator, out *seams.Assertion) {
			a.kind = "webauthn.create"
			*out = a.assert(r.challenge(seams.PurposeGoLive, digestA))
		},
		"another challenge": func(r *rig, a *authenticator, out *seams.Assertion) {
			other := a.assert(r.challenge(seams.PurposeGoLive, digestA))
			out.ClientDataJSON = other.ClientDataJSON
		},
		"not JSON":    func(_ *rig, _ *authenticator, out *seams.Assertion) { out.ClientDataJSON = []byte("{") },
		"key in data": func(_ *rig, a *authenticator, out *seams.Assertion) { out.AuthenticatorData = a.authData(true) },
	}
	for name, bend := range bends {
		t.Run(name, func(t *testing.T) { refusedAssertion(t, bend, chain.CodePasskeyRefused) })
	}
}

// @obligation UE-24
// TestUE24AnEnrolCodeIsSingleUse proves an enrol code registers one passkey and is refused the second time.
func TestUE24AnEnrolCodeIsSingleUse(t *testing.T) {
	r := newRig(t)
	code, err := IssueCode(r.dir, personA, r.clock.now)
	if err != nil {
		t.Fatal(err)
	}
	first := newAuthenticator(t)
	if _, err := r.v.Enrol(context.Background(), code, first.register(r.challenge(PurposeEnrol, ""))); err != nil {
		t.Fatalf("got %v, want the first use accepted", err)
	}
	r.persons = append(r.persons, "01M8C0000000000000000000C0")
	_, err = r.v.Enrol(context.Background(), code, newAuthenticator(t).register(r.challenge(PurposeEnrol, "")))
	if !seamstest.IsCode(err, chain.CodePasskeyEnrolCode) {
		t.Fatalf("got %v, want passkey-enrol-code", err)
	}
}

// @obligation UE-24
// TestUE24AnEnrolCodeExpiresAtTenMinutes proves a code works just before 10 minutes and is refused at 10 minutes.
func TestUE24AnEnrolCodeExpiresAtTenMinutes(t *testing.T) {
	r := newRig(t)
	code, err := IssueCode(r.dir, personA, r.clock.now)
	if err != nil {
		t.Fatal(err)
	}
	r.clock.advance(CodeLife)
	_, err = r.v.Enrol(context.Background(), code, newAuthenticator(t).register(r.challenge(PurposeEnrol, "")))
	if !seamstest.IsCode(err, chain.CodePasskeyEnrolCode) {
		t.Fatalf("got %v at 10 minutes, want passkey-enrol-code", err)
	}
	late := newRig(t)
	code, _ = IssueCode(late.dir, personA, late.clock.now)
	late.clock.advance(CodeLife - time.Second)
	if _, err := late.v.Enrol(context.Background(), code,
		newAuthenticator(t).register(late.challenge(PurposeEnrol, ""))); err != nil {
		t.Fatalf("got %v just before 10 minutes, want it accepted", err)
	}
}

// @obligation UE-24
// TestUE24EnrolRefusesABadRegistration proves enrolment refuses another algorithm, a missing UV flag, another
// origin, a credential id that differs, a second passkey for the same person and a person outside the policy, and
// that a refused registration leaves the code usable.
func TestUE24EnrolRefusesABadRegistration(t *testing.T) {
	bends := map[string]func(*authenticator){
		"alg -8":         func(a *authenticator) { a.alg = -8 },
		"no UV":          func(a *authenticator) { a.flags = flagUP },
		"another origin": func(a *authenticator) { a.origin = "https://evil.example.test" },
	}
	for name, bend := range bends {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			a := newAuthenticator(t)
			bend(a)
			if err := r.enrolWith(personA, a); !seamstest.IsCode(err, chain.CodePasskeyRefused) {
				t.Fatalf("got %v, want passkey-refused", err)
			}
		})
	}
	r := newRig(t)
	code, _ := IssueCode(r.dir, personA, r.clock.now)
	registration := newAuthenticator(t).register(r.challenge(PurposeEnrol, ""))
	registration.CredentialID = []byte("another")
	if _, err := r.v.Enrol(context.Background(), code, registration); !seamstest.IsCode(err, chain.CodePasskeyRefused) {
		t.Fatalf("got %v for another credential id, want passkey-refused", err)
	}
	if _, err := r.v.Enrol(context.Background(), code,
		newAuthenticator(t).register(r.challenge(PurposeEnrol, ""))); err != nil {
		t.Fatalf("got %v, want the code still usable after a refused registration", err)
	}
	if err := r.enrolWith(personA, newAuthenticator(t)); !errors.Is(err, ErrRegistered) {
		t.Fatalf("got %v for a second passkey, want ErrRegistered", err)
	}
	r.persons = []string{personA}
	if err := r.enrolWith(personB, newAuthenticator(t)); !errors.Is(err, ErrNotInPolicy) {
		t.Fatalf("got %v for a person outside the policy, want ErrNotInPolicy", err)
	}
}

// TestNewRefusesAnOriginThatIsNotAPlainHTTPSOrigin proves the verifier needs its seams and an https origin with no
// path, and takes http on localhost.
func TestNewRefusesAnOriginThatIsNotAPlainHTTPSOrigin(t *testing.T) {
	persons := func(context.Context) ([]string, error) { return nil, nil }
	now := func() time.Time { return time.Unix(0, 0) }
	for _, bad := range []string{
		"", "http://runtime.example.test", "https://runtime.example.test/x",
		"https://runtime.example.test?x=1", "https://a@runtime.example.test", "https://", "://",
	} {
		if _, err := New(Options{Dir: t.TempDir(), Origin: bad, Persons: persons, Now: now}); err == nil {
			t.Fatalf("got %q accepted, want it refused", bad)
		}
	}
	if _, err := New(Options{Origin: origin}); err == nil {
		t.Fatal("got a verifier with no seams")
	}
	v, err := New(Options{Dir: t.TempDir(), Origin: "http://localhost:8080", Persons: persons, Now: now})
	if err != nil || v.RPID() != "localhost" {
		t.Fatalf("got %v, want localhost taken", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0o600)
	if _, err := New(Options{Dir: file, Origin: origin, Persons: persons, Now: now}); err == nil {
		t.Fatal("got a verifier over a folder it cannot make")
	}
}

// TestIssueCodeRefusesAnythingButAPersonID proves a code is only made for a Baori person id, and that a folder it
// cannot write refuses.
func TestIssueCodeRefusesAnythingButAPersonID(t *testing.T) {
	if _, err := IssueCode(t.TempDir(), "../etc", time.Unix(0, 0)); err == nil {
		t.Fatal("got a code for a path, want it refused")
	}
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0o600)
	if _, err := IssueCode(file, personA, time.Unix(0, 0)); err == nil {
		t.Fatal("got a code in a folder it cannot make")
	}
	code, err := IssueCode(t.TempDir(), strings.ToLower(personA), time.Unix(0, 0))
	if err != nil || len(code) != 23 {
		t.Fatalf("got %q, %v, want a grouped code for a lower-case id", code, err)
	}
}

// TestChallengesStayBounded proves the server keeps at most maxOpen challenges and forgets the ones past their life.
func TestChallengesStayBounded(t *testing.T) {
	r := newRig(t)
	first := r.challenge(seams.PurposeShow, digestA)
	r.clock.advance(time.Millisecond)
	for range maxOpen {
		r.challenge(seams.PurposeShow, digestA)
	}
	if len(r.v.open) != maxOpen {
		t.Fatalf("got %d open, want %d", len(r.v.open), maxOpen)
	}
	if _, ok := r.v.open[first.ID]; ok {
		t.Fatal("got the oldest challenge kept past the bound")
	}
	r.v.spent["old"] = r.clock.now
	r.clock.advance(ChallengeLife + time.Second)
	r.challenge(seams.PurposeShow, digestB)
	if len(r.v.open) != 1 || len(r.v.spent) != 0 {
		t.Fatalf("got %d open and %d spent, want the late ones forgotten", len(r.v.open), len(r.v.spent))
	}
}

// TestCountersAndRecordsOnABrokenFolder proves a counter file that cannot be read refuses the assertion and an
// unreadable record is skipped.
func TestCountersAndRecordsOnABrokenFolder(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	counter := filepath.Join(r.dir, folder, personA+".counter")
	if err := os.WriteFile(counter, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA))); err == nil || seamstest.IsCode(err, "") {
		t.Fatalf("got %v, want an error for an unreadable counter", err)
	}
	_ = os.Remove(counter)
	_ = os.Mkdir(counter, 0o700)
	if _, err := r.v.store.counter(personA); err == nil {
		t.Fatal("got a counter read from a folder")
	}
	if err := r.v.store.setCounter(personA, 3); err == nil {
		t.Fatal("got a counter written over a folder")
	}
	_ = os.WriteFile(filepath.Join(r.dir, folder, personB+".json"), []byte("{"), 0o600)
	if _, _, ok := r.v.store.find([]byte("x")); ok {
		t.Fatal("got a credential from a broken record")
	}
	if _, ok := publicKey("!"); ok {
		t.Fatal("got a key from text that is not base64")
	}
}

// TestPersonsThatCannotBeReadRefuse proves a policy that cannot be read refuses the assertion with no code.
func TestPersonsThatCannotBeReadRefuse(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	r.v.opts.Persons = func(context.Context) ([]string, error) { return nil, errors.New("disk") }
	_, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA)))
	if err == nil || codeOf(err) != "failed" {
		t.Fatalf("got %v, want an error with no code", err)
	}
}

// TestStoreRefusesRepeatsAndBrokenFolders proves a code is taken once, a record is written once and a folder that
// cannot be written refuses each write.
func TestStoreRefusesRepeatsAndBrokenFolders(t *testing.T) {
	r := newRig(t)
	if err := r.v.store.takeCode("NOPE"); !seamstest.IsCode(err, chain.CodePasskeyEnrolCode) {
		t.Fatalf("got %v, want a code that is not there refused", err)
	}
	key := newAuthenticator(t).key
	if err := r.v.store.add(personA, []byte("id"), &key.PublicKey, r.clock.now); err != nil {
		t.Fatal(err)
	}
	if err := r.v.store.add(personA, []byte("id"), &key.PublicKey, r.clock.now); !errors.Is(err, ErrRegistered) {
		t.Fatalf("got %v, want ErrRegistered", err)
	}
	broken := store{dir: filepath.Join(t.TempDir(), "missing")}
	if err := broken.add(personA, []byte("id"), &key.PublicKey, r.clock.now); err == nil {
		t.Fatal("got a record in a folder that is not there")
	}
	if err := broken.setCounter(personA, 1); err == nil {
		t.Fatal("got a counter in a folder that is not there")
	}
	codes := filepath.Join(r.dir, folder, codesFolder)
	_ = os.RemoveAll(codes)
	_ = os.WriteFile(codes, nil, 0o600)
	if _, err := IssueCode(r.dir, personA, r.clock.now); err == nil {
		t.Fatal("got a code kept where the codes folder is a file")
	}
}

// TestEnrolRefusesAnotherChallengeOrAPolicyItCannotRead proves an enrol answering a challenge of another purpose is
// passkey-refused and a policy that cannot be read refuses with no code.
func TestEnrolRefusesAnotherChallengeOrAPolicyItCannotRead(t *testing.T) {
	r := newRig(t)
	code, _ := IssueCode(r.dir, personA, r.clock.now)
	_, err := r.v.Enrol(context.Background(), code, newAuthenticator(t).register(r.challenge(seams.PurposeShow, "")))
	if !seamstest.IsCode(err, chain.CodePasskeyRefused) {
		t.Fatalf("got %v, want passkey-refused", err)
	}
	r.v.opts.Persons = func(context.Context) ([]string, error) { return nil, errors.New("disk") }
	_, err = r.v.Enrol(context.Background(), code, newAuthenticator(t).register(r.challenge(PurposeEnrol, "")))
	if err == nil || codeOf(err) != "failed" {
		t.Fatalf("got %v, want an error with no code", err)
	}
	attestation := newAuthenticator(t).register(r.challenge(PurposeEnrol, ""))
	attestation.AttestationObject = []byte{0xa0}
	r.v.opts.Persons = func(context.Context) ([]string, error) { return r.persons, nil }
	if _, err := r.v.Enrol(context.Background(), code, attestation); !seamstest.IsCode(err, chain.CodePasskeyRefused) {
		t.Fatalf("got %v, want a broken attestation refused", err)
	}
}

// @obligation UE-24
// TestUE24AnAuthenticatorThatDoesNotCountIsAccepted proves a stored and a received counter both 0 (a synced platform
// passkey, WebAuthn section 6.1.1) verify again and again, and once the counter rose a 0 or an equal one is refused.
func TestUE24AnAuthenticatorThatDoesNotCountIsAccepted(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	a.still = true
	for range 2 {
		if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
			a.assert(r.challenge(seams.PurposeGoLive, digestA))); err != nil {
			t.Fatalf("a passkey that does not count was refused: %v", err)
		}
	}
	a.counter = 5
	if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA))); err != nil {
		t.Fatalf("a rising counter was refused: %v", err)
	}
	for _, again := range []uint32{0, 5} {
		a.counter = again
		_, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
			a.assert(r.challenge(seams.PurposeGoLive, digestA)))
		if !seamstest.IsCode(err, chain.CodePasskeyRefused) {
			t.Fatalf("a counter of %d after 5 got %v, want passkey-refused", again, err)
		}
	}
}
