package policy

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func auditLines(t *testing.T, s *seeded) []chain.AuditRecord {
	t.Helper()
	var records []chain.AuditRecord
	scanner := bufio.NewScanner(strings.NewReader(s.audit.String()))
	for scanner.Scan() {
		var record chain.AuditRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	return records
}

// TestAuditRecords writes an audit record for a policy acceptance, a policy refusal and break glass, each with its
// event, code, key id, person and digest and none holding key material, an email, a number or body contents.
//
// @obligation AC-63
func TestAuditRecords(t *testing.T) {
	s := seed(t)
	next := nextOf(t, s.first, withPeople("canary@example.test", "+31600000000"))
	if _, _, err := s.keeper.Offer(bundleOf(t, payloadOf(t, next), s.ring.a)); err != nil {
		t.Fatal(err)
	}
	current := currentOf(t, next)
	refused := nextOf(t, current, nil)
	if _, _, err := s.keeper.Offer(bundleOf(t, payloadOf(t, refused), s.ring.outside)); err == nil {
		t.Fatal("got a policy signed outside accepted")
	}
	glass := nextOf(t, current, func(p *contract.TrustPolicy) { p.Keys = append(p.Keys, s.ring.n.entry) })
	if _, err := s.keeper.Glass(bundleOf(t, payloadOf(t, glass), s.ring.n)); err != nil {
		t.Fatal(err)
	}
	wantRecords(t, auditLines(t, s), []chain.AuditRecord{
		{Event: chain.EventPolicyAccepted, KeyID: string(s.ring.a.entry.KeyID), Person: personA},
		{Event: chain.EventPolicyRefused, Code: codeSignerOutside, KeyID: string(s.ring.outside.entry.KeyID)},
		{Event: chain.EventBreakGlass, KeyID: string(s.ring.n.entry.KeyID), Person: personN},
	})
	for _, secret := range []string{"canary@example.test", "+31600000000", s.ring.a.entry.PublicKey, "acme-shop"} {
		if strings.Contains(s.audit.String(), secret) {
			t.Fatal("got a personal value or key material in the audit log")
		}
	}
}

func wantRecords(t *testing.T, records, want []chain.AuditRecord) {
	t.Helper()
	if len(records) != len(want) {
		t.Fatalf("got %d records, want %d", len(records), len(want))
	}
	for i, record := range records {
		if !strings.HasPrefix(record.Digest, "sha256:") || record.At.IsZero() {
			t.Errorf("record %d: got %+v, want a digest and a time", i, record)
		}
		record.Digest, record.At = "", want[i].At
		if record != want[i] {
			t.Errorf("record %d: got %+v, want %+v", i, record, want[i])
		}
	}
}

// TestOfferAnswersAPolicyItHolds returns a policy the store holds with stored false and changes nothing.
func TestOfferAnswersAPolicyItHolds(t *testing.T) {
	s := seed(t)
	signed, stored, err := s.keeper.Offer(bundleOf(t, s.first.Signed.Payload, s.ring.a))
	if err != nil || stored || signed.Digest != s.first.Signed.Digest {
		t.Fatalf("got %v %v, want the held policy unchanged", stored, err)
	}
	if _, _, err := s.keeper.Offer([]byte(`{}`)); err == nil {
		t.Fatal("got a bundle that does not read accepted")
	}
}

// TestOfferNeedsAPolicyInForce refuses a policy and break glass on a server that holds none.
func TestOfferNeedsAPolicyInForce(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	keeper := &Keeper{Chain: newChain(t), Store: store}
	if _, _, err := keeper.Offer(nil); !errors.Is(err, ErrNoPolicy) {
		t.Fatalf("got %v, want ErrNoPolicy", err)
	}
	if _, err := keeper.Glass(nil); !errors.Is(err, ErrNoPolicy) {
		t.Fatalf("got %v, want ErrNoPolicy", err)
	}
}

// TestFirstPolicyRefusals refuses a first policy that is not sequence 1, names a previous one, or is signed by too
// few of its own presence keys.
func TestFirstPolicyRefusals(t *testing.T) {
	c := newChain(t)
	ring := newRing(t)
	cases := map[string]struct {
		change  func(*contract.TrustPolicy)
		signers []testKey
		code    string
	}{
		"sequence 2": {change: func(p *contract.TrustPolicy) { p.Sequence = 2 }, code: codeSequenceSkipped},
		"a previous": {
			change: func(p *contract.TrustPolicy) { p.Previous = basePolicy(ring).Previous }, code: codePreviousWrong,
		},
		"too few":      {change: func(p *contract.TrustPolicy) { p.SignersRequired = 2 }, code: codeSignaturesShort},
		"the test key": {signers: []testKey{ring.test}, code: codeSignaturesShort},
		"too long": {
			change: func(p *contract.TrustPolicy) { p.ExpiresAt = "2027-06-01T09:00:01Z" }, code: codeExpiryTooLong,
		},
		"an outsider":   {signers: []testKey{ring.outside}, code: codeSignerOutside},
		"a bad created": {change: func(p *contract.TrustPolicy) { p.CreatedAt = notATime }, code: ""},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			policy := firstPolicy(ring)
			if one.change != nil {
				one.change(&policy)
			}
			signers := one.signers
			if signers == nil {
				signers = []testKey{ring.a}
			}
			_, err := c.First(bundleOf(t, payloadOf(t, policy), signers...))
			if one.code == "" {
				if !errors.Is(err, ErrNotPolicy) {
					t.Fatalf("got %v, want ErrNotPolicy", err)
				}
				return
			}
			refusedWith(t, err, one.code)
		})
	}
}

// TestFirstPolicyBundleMustRead refuses a first policy whose bundle does not read.
func TestFirstPolicyBundleMustRead(t *testing.T) {
	if _, err := newChain(t).First([]byte(`{}`)); err == nil {
		t.Fatal("got a bundle that does not read accepted")
	}
}

// TestBrokenRecordsAreReported reports a break glass record and a stored policy that do not read.
func TestBrokenRecordsAreReported(t *testing.T) {
	s := seed(t)
	dir := s.keeper.Store.dir
	if until, err := s.keeper.Store.HeldUntil(); err != nil || !until.IsZero() {
		t.Fatalf("got %v %v, want no hold", until, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "9-x"+glassSuffix), []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.keeper.Hold(); err == nil {
		t.Fatal("got a hold from a record that does not read")
	}
	name := nameOf(1, s.first.Signed.Digest)
	if err := os.Remove(filepath.Join(dir, name+bundleSuffix)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.keeper.Offer(nil); err == nil {
		t.Fatal("got a store missing a bundle read")
	}
	if err := os.WriteFile(filepath.Join(dir, name+bundleSuffix), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(dir, "2-"+strings.Repeat("b", 64)+payloadSuffix)
	if err := os.WriteFile(stray, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.keeper.Store.Accepted("sha256:x"); err == nil {
		t.Fatal("got a policy that does not match its name read")
	}
}

// TestAuditLogOpensBesideThePolicies appends audit records to a file in the policy folder.
func TestAuditLogOpensBesideThePolicies(t *testing.T) {
	s := seed(t)
	file, err := s.keeper.Store.OpenAudit()
	if err != nil {
		t.Fatal(err)
	}
	log := &chain.AuditLog{W: file}
	if err := log.Record(chain.AuditRecord{Event: chain.EventPolicyAccepted}); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(s.keeper.Store.dir, auditName))
	if err != nil || !strings.Contains(string(raw), "policy-accepted") {
		t.Fatalf("got %q %v, want the record", raw, err)
	}
}
