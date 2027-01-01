package awssm_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/awssm"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/keystoretest"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

const (
	opCreate = "CreateSecret"
	opTag    = "TagResource"
	opGet    = "GetSecretValue"
	opList   = "ListSecrets"
)

var _ keystore.Backend = (*awssm.Secrets)(nil)

func backend(t *testing.T) (*fakeSecrets, *awssm.Secrets) {
	t.Helper()
	fake := &fakeSecrets{held: map[string]*secret{}, pageLen: 2}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	fake.held["baori/env1/BAORI_MEMORY_KEY"] = &secret{value: []byte("x"), tags: map[string]string{}}
	fake.held["baori/keys/production/nested/s1@x"] = &secret{value: []byte("x"), tags: map[string]string{}}
	b, err := awssm.New(&call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL},
		Host:     "secretsmanager", Service: "secretsmanager", Retry: call.Retry{Attempts: 1},
	}, "baori/keys/production/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		for _, operation := range fake.called {
			if !slices.Contains([]string{opCreate, opTag, opGet, opList}, operation) {
				t.Errorf("AC-29 the key store called %s", operation)
			}
		}
	})
	return fake, b
}

// @obligation AC-32
// keptID is the key the tests keep.
const keptID = "s1:k"

func TestAC32TheSecretsManagerBackendPassesTheConformanceSuite(t *testing.T) {
	keystoretest.Run(t, func(t *testing.T) keystore.Backend {
		t.Helper()
		_, b := backend(t)
		return b
	})
}

// @obligation AC-29
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC29AKeySecretIsCreatedOnceAndMarkedByTagsOnly(t *testing.T) {
	ctx := context.Background()
	fake, b := backend(t)
	if err := b.Create(ctx, "k1:abc", []byte("record")); err != nil {
		t.Fatal(err)
	}
	held := fake.held["baori/keys/production/k1@abc"]
	if held == nil || string(held.value) != "record" || held.tags["baori:key-id"] != "k1:abc" {
		t.Fatalf("AC-29 the secret is %+v", held)
	}
	if err := b.Create(ctx, "k1:abc", []byte("other")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("AC-29 a second create: %v", err)
	}
	for range 2 {
		if err := b.Append(ctx, "k1:abc", []byte(`{"kind":"retire"}`)); err != nil {
			t.Fatal(err)
		}
	}
	if _, markers, err := b.Read(ctx, "k1:abc"); err != nil || len(markers) != 1 {
		t.Fatalf("AC-29 a retried marker added %d markers, %v", len(markers), err)
	}
	if string(held.value) != "record" {
		t.Fatal("AC-29 the secret value changed")
	}
	if err := b.Append(ctx, "k1:abc", []byte(strings.Repeat("x", 181))); !errors.Is(err, awssm.ErrSecrets) {
		t.Fatalf("AC-29 an oversized marker: %v", err)
	}
	for _, id := range []cryptojob.KeyID{"", "a/b", "../x"} {
		if err := b.Create(ctx, id, []byte("x")); !errors.Is(err, awssm.ErrSecrets) {
			t.Fatalf("AC-29 the id %q: %v", id, err)
		}
		if err := b.Append(ctx, id, []byte("x")); !errors.Is(err, awssm.ErrSecrets) {
			t.Fatalf("AC-29 the id %q: %v", id, err)
		}
		if _, _, err := b.Read(ctx, id); !errors.Is(err, awssm.ErrSecrets) {
			t.Fatalf("AC-29 the id %q: %v", id, err)
		}
	}
	held.tags["baori:marker:bad"] = "!!"
	if _, _, err := b.Read(ctx, "k1:abc"); !errors.Is(err, awssm.ErrSecrets) {
		t.Fatalf("AC-29 a damaged marker tag: %v", err)
	}
	fake.held["baori/keys/production/k1@empty"] = &secret{tags: map[string]string{}}
	if _, _, err := b.Read(ctx, "k1:empty"); !errors.Is(err, awssm.ErrSecrets) {
		t.Fatalf("AC-29 an empty secret: %v", err)
	}
}

// @obligation AC-34
//
//nolint:gocognit // one scenario, read top to bottom
func TestAC34ARefusedCallNamesTheKeyIDOnly(t *testing.T) {
	ctx := context.Background()
	material := keystoretest.Material(t)
	for _, operation := range []string{opCreate, opTag, opGet, opList} {
		fake, b := backend(t)
		if operation != opCreate {
			if err := b.Create(ctx, keptID, material); err != nil {
				t.Fatal(err)
			}
		}
		fake.fail = operation
		errs := []error{b.Create(ctx, keptID, material), b.Append(ctx, keptID, []byte("{}"))}
		_, _, err := b.Read(ctx, keptID)
		errs = append(errs, err)
		_, err = b.IDs(ctx)
		errs = append(errs, err)
		failed := 0
		for _, err := range errs {
			if errors.Is(err, awssm.ErrSecrets) {
				failed++
			}
			keystoretest.NoMaterial(t, err, material)
		}
		if failed == 0 {
			t.Fatalf("AC-34 a refused %s gave no error", operation)
		}
	}
	if _, err := awssm.New(nil, awssm.Prefix); !errors.Is(err, awssm.ErrSecrets) {
		t.Fatalf("AC-34 no client: %v", err)
	}
	for _, prefix := range []string{"", "baori/", "baori/keys", "other/keys/", "baori/keys/a b/"} {
		if _, err := awssm.New(&call.Client{}, prefix); !errors.Is(err, awssm.ErrSecrets) {
			t.Fatalf("AC-34 the prefix %q: %v", prefix, err)
		}
	}
}

// @obligation AC-29
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC29TheGuardRoleMayOnlyCreateAndTagKeySecrets(t *testing.T) {
	const account, region = "123456789012", "eu-west-1"
	boundary, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Join(strings.Fields(boundary), "")) > 6144 {
		t.Fatalf("AC-29 the boundary is over the 6144-character managed policy limit: %d", len(boundary))
	}
	for name, text := range map[string]string{
		"boundary": boundary, "runtime role": driver.RuntimePolicy(account, region),
	} {
		var policy struct {
			Statement []struct {
				Action   any `json:"Action"`
				Resource any `json:"Resource"`
			} `json:"Statement"`
		}
		if err := json.Unmarshal([]byte(text), &policy); err != nil {
			t.Fatal(err)
		}
		grants := map[string][]string{}
		for _, statement := range policy.Statement {
			for _, action := range list(statement.Action) {
				if strings.HasPrefix(action, "secretsmanager:") || action == "*" {
					grants[action] = append(grants[action], list(statement.Resource)...)
				}
			}
		}
		keys := "arn:aws:secretsmanager:" + map[bool]string{true: "*", false: region}[name == "boundary"] + ":" +
			account + ":secret:" + strings.TrimSuffix(awssm.Prefix, "/") + "/*"
		want := map[string][]string{
			"secretsmanager:CreateSecret": {keys}, "secretsmanager:TagResource": {keys},
			"secretsmanager:ListSecrets": {"*"},
		}
		for action, resources := range want {
			if !slices.Equal(grants[action], resources) {
				t.Fatalf("AC-29 the %s grants %s on %v, want %v", name, action, grants[action], resources)
			}
		}
		for _, banned := range []string{
			"secretsmanager:PutSecretValue", "secretsmanager:UpdateSecret", "secretsmanager:DeleteSecret",
			"secretsmanager:*", "*",
		} {
			if _, found := grants[banned]; found {
				t.Fatalf("AC-29 the %s grants %s", name, banned)
			}
		}
	}
}

func list(v any) []string {
	switch held := v.(type) {
	case string:
		return []string{held}
	case []any:
		out := []string{}
		for _, item := range held {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// @obligation AC-30
func TestAC30AFolderSaysWhichNamedKeysItLacks(t *testing.T) {
	fake, b := backend(t)
	if err := b.Create(t.Context(), keptID, keystoretest.Material(t)); err != nil {
		t.Fatal(err)
	}
	if err := b.Check(t.Context(), []cryptojob.KeyID{keptID}); err != nil {
		t.Fatalf("AC-30 a folder with each named key gave %v", err)
	}
	err := b.Check(t.Context(), []cryptojob.KeyID{keptID, "s1:gone", "s1:older"})
	if !errors.Is(err, awssm.ErrSecrets) || !strings.Contains(err.Error(), "no key s1:gone, s1:older under ") {
		t.Fatalf("AC-30 two missing keys gave %v", err)
	}
	fake.fail = opGet
	if err := b.Check(t.Context(), []cryptojob.KeyID{keptID}); err == nil || strings.Contains(err.Error(), "no key") {
		t.Fatalf("AC-30 a folder that cannot be read gave %v", err)
	}
}
