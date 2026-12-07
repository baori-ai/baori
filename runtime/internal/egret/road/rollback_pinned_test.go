package road

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// servingDoc names another serving release on a request document.
func servingDoc(doc map[string]any, serving string) map[string]any {
	doc[fieldServing] = serving
	return doc
}

// expiringDoc gives a request document an expires_at.
func expiringDoc(doc map[string]any, expires time.Time) map[string]any {
	doc[fieldExpires] = expires.UTC().Format(time.RFC3339)
	return doc
}

// auditLines reads the JSON lines an audit log wrote.
func auditLines(t *testing.T, raw *bytes.Buffer) []chain.AuditRecord {
	t.Helper()
	var out []chain.AuditRecord
	for _, line := range strings.Split(strings.TrimSpace(raw.String()), "\n") {
		if line == "" {
			continue
		}
		var record chain.AuditRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		out = append(out, record)
	}
	return out
}

// @obligation EF-15 AC-23
// EF-15: with an injected clock a rollback one second before expires_at, at expires_at and one second after (inside
// the 5 s skew) is accepted; one read more than 5 s after expires_at, one living more than 300 s, one expiring before
// it was issued and one issued more than 5 s ahead are refused with rollback-expired.
func TestEF15RollbackExpiresAtTheEdges(t *testing.T) {
	issued := now.Add(-requestLife)
	for _, at := range []time.Duration{-time.Second, 0, time.Second, RequestSkew} {
		rig := newRollbackRig(t)
		rig.options.Now = func() time.Time { return now.Add(at) }
		rig.put(t, rollbackDoc(release(4), 10, issued, policyDigest)).is(t, http.StatusOK, "")
	}
	refused := map[string]map[string]any{
		"past the skew": rollbackDoc(release(4), 10, issued.Add(-RequestSkew-time.Second), policyDigest),
		"over 300 s":    expiringDoc(rollbackDoc(release(4), 10, now, policyDigest), now.Add(requestLife+time.Second)),
		"before issued": expiringDoc(rollbackDoc(release(4), 10, now, policyDigest), now),
		"issued ahead":  rollbackDoc(release(4), 10, now.Add(RequestSkew+time.Second), policyDigest),
	}
	for name, doc := range refused {
		t.Run(name, func(t *testing.T) {
			rig := newRollbackRig(t)
			rig.put(t, doc).is(t, http.StatusConflict, chain.CodeRollbackExpired)
			if len(rig.rerun.ran) != 0 {
				t.Fatal("an expired rollback ran")
			}
		})
	}
}

// @obligation EF-15 AC-24
// EF-15: a rollback signed while release A served is refused with rollback-not-serving once release B serves, and
// when no release serves; the sequence keeps its single-use meaning, so a replay after a restart (a new handler on the
// same sequences folder) is refused with rollback-old-sequence.
func TestEF15RollbackIsPinnedToTheServingReleaseAndUsedOnce(t *testing.T) {
	rig := newRollbackRig(t)
	rig.put(t, servingDoc(rollbackDoc(release(4), 10, now, policyDigest), release(5))).is(t, http.StatusConflict,
		chain.CodeRollbackNotServing)
	none := approved()
	none.Releases[5].Serving = false
	rig.options.Approved = none
	rig.put(t, rollbackDoc(release(4), 10, now, policyDigest)).is(t, http.StatusConflict, chain.CodeRollbackNotServing)

	dir := t.TempDir()
	first := newRollbackRig(t)
	first.options.Sequences = &Sequences{Dir: dir}
	doc := rollbackDoc(release(4), 10, now, policyDigest)
	first.put(t, doc).is(t, http.StatusOK, "")
	restarted := newRollbackRig(t)
	restarted.options.Sequences = &Sequences{Dir: dir}
	restarted.put(t, doc).is(t, http.StatusConflict, chain.CodeRollbackOldSequence)
	if len(rig.rerun.ran)+len(restarted.rerun.ran) != 0 {
		t.Fatal("a refused rollback ran")
	}
}

// @obligation EF-14 AC-25 AC-41
// EF-14: a rollback to a pulled release is refused with rollback-target-pulled and its sentence, even after the
// release left the last five approved, and an unreadable pulled store is state-not-writable; an accepted rollback
// writes an audit record with the signer key, the request digest and the time.
func TestEF14RollbackToAPulledReleaseIsRefused(t *testing.T) {
	dir := t.TempDir()
	pulled := &Pulled{Dir: dir}
	if _, _, err := pulled.Mark(staging, release(4), PulledMark{PulledAt: now, RequestDigest: release(30)}); err != nil {
		t.Fatal(err)
	}
	rig := newRollbackRig(t)
	rig.options.Pulled = &Pulled{Dir: dir}
	got := rig.put(t, rollbackDoc(release(4), 10, now, policyDigest))
	got.is(t, http.StatusConflict, chain.CodeRollbackTargetPulled)
	if got.body["sentence"] != chain.Sentence(chain.CodeRollbackTargetPulled) || len(rig.rerun.ran) != 0 {
		t.Fatalf("got %v, want the pulled sentence and nothing run", got.body)
	}
	gone := newRollbackRig(t)
	gone.options.Pulled = &Pulled{Dir: dir}
	if _, _, err := gone.options.Pulled.Mark(staging, release(1), PulledMark{PulledAt: now}); err != nil {
		t.Fatal(err)
	}
	gone.put(t, rollbackDoc(release(1), 10, now, policyDigest)).is(t, http.StatusConflict,
		chain.CodeRollbackTargetPulled)
	broken := newRollbackRig(t)
	broken.options.Pulled = &Pulled{Dir: unwritable}
	broken.put(t, rollbackDoc(release(4), 10, now, policyDigest)).is(t, http.StatusInternalServerError,
		chain.CodeStateNotWritable)

	var log bytes.Buffer
	ok := newRollbackRig(t)
	ok.options.Audit = &chain.AuditLog{W: &log}
	ok.put(t, rollbackDoc(release(5), 10, now, policyDigest)).is(t, http.StatusOK, "")
	oneRecord(t, &log, eventRollbackAccepted, "")
}

// oneRecord checks an audit log holds one record of an event with the signer key, a request digest (this one when
// given) and the time.
func oneRecord(t *testing.T, log *bytes.Buffer, event, digest string) {
	t.Helper()
	records := auditLines(t, log)
	if len(records) != 1 || records[0].Event != event || records[0].KeyID != signerKey ||
		!strings.HasPrefix(records[0].Digest, "sha256:") || (digest != "" && records[0].Digest != digest) ||
		!records[0].At.Equal(now) {
		t.Fatalf("got %+v, want one %s record", records, event)
	}
}
