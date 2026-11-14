package conformance

import (
	"reflect"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func expiry(t suite.T, h Harness) {
	t.Helper()
	t.Run("13 AC-10 an approval expires only once its deadline has come, and only once", func(t suite.T) {
		expires(t, fresh(t, h))
	})
	t.Run("14 AC-10 a reminder and an escalation are each marked once when due", func(t suite.T) {
		nudges(t, fresh(t, h))
	})
	t.Run("15 AC-10 a repeat is found within its window and forgotten at its expiry", func(t suite.T) {
		repeats(t, fresh(t, h))
	})
	t.Run("16 AC-19 two repeat scopes never see each other's keys", func(t suite.T) { scopesApart(t, fresh(t, h)) })
}

func expires(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	asked := approvalOf(approvalID, "r1")
	asked.ExpiresAt = noon()
	must(t, s.CreateApproval(asked))
	if _, done, err := s.ExpireApproval(approvalID, noon().Add(-time.Second)); err != nil || done {
		t.Fatalf("one second early the approval expired (%v)", err)
	}
	got, done, err := s.ExpireApproval(approvalID, noon())
	if err != nil || !done || got.Status != store.ApprovalExpired {
		t.Fatalf("at its deadline the approval is %s (%v)", got.Status, err)
	}
	if _, again, err := s.ExpireApproval(approvalID, noon()); err != nil || again {
		t.Fatalf("an expired approval expired twice (%v)", err)
	}
}

func nudges(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	asked := approvalOf(approvalID, "r1")
	asked.RemindAt, asked.EscalateAt = noon(), noon().Add(time.Hour)
	must(t, s.CreateApproval(asked))
	steps := []struct {
		at   time.Time
		want []string
	}{
		{noon().Add(-time.Second), []string{}},
		{noon(), []string{store.NudgeRemind}},
		{noon().Add(2 * time.Hour), []string{store.NudgeEscalate}},
		{noon().Add(3 * time.Hour), []string{}},
	}
	for _, step := range steps {
		_, marked, err := s.NudgeApproval(approvalID, step.at)
		if err != nil || !reflect.DeepEqual(marked, step.want) {
			t.Fatalf("at %s the nudges marked are %v (%v), want %v", step.at, marked, err, step.want)
		}
	}
}

func repeats(t suite.T, s store.Store) {
	t.Helper()
	record := store.Repeat{Scope: "key:k1", Key: "idem-1", Digest: "d", RunID: "r1", Expires: noon()}
	must(t, s.SaveRepeat(record))
	got, found, err := s.Repeat("key:k1", "idem-1", noon().Add(-time.Second))
	if err != nil || !found || !reflect.DeepEqual(got, record) {
		t.Fatalf("within its window the repeat is %+v found %v (%v)", got, found, err)
	}
	if _, found, err := s.Repeat("key:k1", "idem-1", noon()); err != nil || found {
		t.Fatalf("at its expiry the repeat was still found (%v)", err)
	}
	record.Expires = noon().Add(time.Hour)
	must(t, s.SaveRepeat(record))
	if _, found, err := s.Repeat("key:k1", "idem-1", noon()); err != nil || !found {
		t.Fatalf("a repeat saved again was not found (%v)", err)
	}
}

func scopesApart(t suite.T, s store.Store) {
	t.Helper()
	must(t, s.SaveRepeat(store.Repeat{Scope: tenantA, Key: "k", RunID: "ra", Expires: noon().Add(time.Hour)}))
	must(t, s.SaveRepeat(store.Repeat{Scope: "tenant-b", Key: "k", RunID: "rb", Expires: noon().Add(time.Hour)}))
	for scope, run := range map[string]string{tenantA: "ra", "tenant-b": "rb"} {
		got, found, err := s.Repeat(scope, "k", noon())
		if err != nil || !found || got.RunID != run {
			t.Fatalf("scope %s read %+v (%v), want run %s", scope, got, err, run)
		}
	}
	if _, found, err := s.Repeat("tenant-c", "k", noon()); err != nil || found {
		t.Fatalf("a third scope read another scope's key (%v)", err)
	}
}
