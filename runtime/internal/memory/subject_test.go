package memory_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
)

const (
	customer = "customer"
	notes    = "customer-notes"
	c42      = "c-42"
)

func TestMemoryGuard8TheDigestHidesTheIDAndIsTheSameForTheSameSubject(t *testing.T) {
	key := []byte("guard key")
	digest := memorytest.Digest(t, key, customer, c42)
	if strings.Contains(digest, c42) || len(digest) != 76 || !strings.HasPrefix(digest, "hmac-sha256:") {
		t.Fatalf("got digest %q", digest)
	}
	if memorytest.Digest(t, key, customer, c42) != digest {
		t.Fatal("the same subject gave two digests")
	}
	if memorytest.Digest(t, key, "order", c42) == digest ||
		memorytest.Digest(t, []byte("other"), customer, c42) == digest {
		t.Fatal("another kind or key gave the same digest")
	}
}

func TestMemoryTheGuardStampsTheTenantOnEveryKey(t *testing.T) {
	key := memory.KeyOf(notes, customer, "abc")
	if key.Tenant != memory.DefaultTenant || key.Memory != notes || key.SubjectKind != customer ||
		key.SubjectDigest != "abc" {
		t.Fatalf("got %+v", key)
	}
}

func TestMemoryGuard4ASubjectReadFromAnUntrustedValueIsRefusedWithTheRulingBSentence(t *testing.T) {
	err := memory.UntrustedSubject(notes, []string{"input.body"})
	want := "the .about() of customer-notes reads input.body, which is untrusted, and only a trusted value may name"
	if !errors.Is(err, memory.ErrSubject) || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v", err)
	}
}

func TestMemoryGuard4AnIDOrAWholeNumberNamesTheSubjectAndNothingElseDoes(t *testing.T) {
	for given, want := range map[any]string{c42: c42, 42.0: "42"} {
		if got, err := memory.SubjectOf(notes, given); err != nil || got != want {
			t.Fatalf("%v gave %q, %v", given, got, err)
		}
	}
	for _, given := range []any{nil, " ", 4.5, true, map[string]any{"id": c42}} {
		_, err := memory.SubjectOf(notes, given)
		if !errors.Is(err, memory.ErrSubject) || !strings.Contains(err.Error(), "gave no id") {
			t.Fatalf("%v gave %v", given, err)
		}
	}
}
