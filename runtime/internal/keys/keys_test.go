package keys_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
)

const (
	refund  = "refund"
	support = "support"
)

func moment() time.Time {
	return time.Date(2026, 11, 7, 6, 0, 0, 0, time.UTC)
}

func writeKeys(t *testing.T, folder, text string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, "keys.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(folder, "keys.json")
}

func keyFile(entries ...string) string {
	return `{"keys":[` + join(entries) + `]}`
}

func join(entries []string) string {
	var out bytes.Buffer
	for i, entry := range entries {
		if i > 0 {
			out.WriteString(",")
		}
		out.WriteString(entry)
	}
	return out.String()
}

func entry(name, value, permissions, expires string) string {
	text := `{"name":"` + name + `","hash":"` + keys.Hash(value) + `","permissions":[` + permissions + `]`
	if expires != "" {
		text += `,"expires":"` + expires + `"`
	}
	return text + "}"
}

func TestTheEmbeddedSchemaIsAByteCopyOfTheContract(t *testing.T) {
	contract, err := os.ReadFile("../../../packages/contract/schema/keys.json")
	if err != nil {
		t.Fatal(err)
	}
	local, err := os.ReadFile("keys.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(contract, local) {
		t.Fatal("keys.schema.json differs from the contract, run go generate ./internal/keys")
	}
}

func TestAC20AKeyExpiringAtTPassesAtTMinusOneSecondAndNotAtT(t *testing.T) {
	now := moment()
	path := writeKeys(t, t.TempDir(), keyFile(entry("desk", "secret-one", `"refund:run"`, "2026-11-07T06:00:00Z")))
	store := keys.NewStore(path)
	if _, ok, err := store.Lookup("secret-one", now.Add(-time.Second)); !ok || err != nil {
		t.Errorf("got %v, %v, want the key a second before it expires", ok, err)
	}
	if _, ok, _ := store.Lookup("secret-one", now); ok {
		t.Error("an expired key was found")
	}
	if _, ok, _ := store.Lookup("wrong", now.Add(-time.Hour)); ok {
		t.Error("a wrong key was found")
	}
}

func TestAC32ARevokedKeyIsRefusedOnTheNextLookup(t *testing.T) {
	now := moment()
	folder := t.TempDir()
	path := writeKeys(t, folder, keyFile(entry("desk", "secret-one", `"support:*"`, "")))
	store := keys.NewStore(path)
	key, ok, err := store.Lookup("secret-one", now)
	if !ok || err != nil || key.Name != "desk" {
		t.Fatalf("got %+v, %v, %v", key, ok, err)
	}
	writeKeys(t, folder, keyFile())
	if _, ok, _ := store.Lookup("secret-one", now); ok {
		t.Error("a revoked key was still found")
	}
}

func TestFR34PermissionsAdmitTheAgentTheGroupOrOperator(t *testing.T) {
	cases := []struct {
		held  []string
		agent string
		group string
		want  bool
	}{
		{[]string{"refund:run"}, refund, support, true},
		{[]string{"support:*"}, refund, support, true},
		{[]string{"support:*"}, refund, "", false},
		{[]string{"operator"}, refund, "", true},
		{[]string{"order-status:run"}, refund, support, false},
	}
	for _, c := range cases {
		if got := (keys.Key{Permissions: c.held}).MayRun(c.agent, c.group); got != c.want {
			t.Errorf("%v on %s in %q: got %v, want %v", c.held, c.agent, c.group, got, c.want)
		}
	}
}

func TestABrokenOrMissingKeysFileHoldsNoKey(t *testing.T) {
	now := moment()
	folder := t.TempDir()
	if _, ok, err := keys.NewStore(filepath.Join(folder, "none.json")).Lookup("x", now); ok || err != nil {
		t.Errorf("got %v, %v, want no key and no error", ok, err)
	}
	if _, ok, err := keys.NewStore("").Lookup("x", now); ok || err != nil {
		t.Errorf("got %v, %v from no file", ok, err)
	}
	for _, text := range []string{"{", `{"keys":[{"name":"a","hash":"x","permissions":["*"]}]}`} {
		path := writeKeys(t, folder, text)
		if _, _, err := keys.NewStore(path).Lookup("x", now); !errors.Is(err, keys.ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", text, err)
		}
	}
}

func TestAKeysPathThatCannotBeReadIsRefused(t *testing.T) {
	if _, _, err := keys.NewStore(t.TempDir()).Lookup("x", moment()); !errors.Is(err, keys.ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid for a folder", err)
	}
}

// @obligation AC-2
func TestPersonalDataIsNotImpliedByOperator(t *testing.T) {
	path := writeKeys(t, t.TempDir(), keyFile(
		entry("ops", "secret-ops", `"operator"`, ""),
		entry("privacy", "secret-privacy", `"personal-data"`, ""),
	))
	store := keys.NewStore(path)
	ops, _, err := store.Lookup("secret-ops", moment())
	if err != nil {
		t.Fatal(err)
	}
	privacy, _, err := store.Lookup("secret-privacy", moment())
	if err != nil {
		t.Fatal(err)
	}
	if ops.Holds(keys.PersonalData) || keys.MayHandlePersonalData(ops, false, false) {
		t.Error("a key holding only operator holds personal-data")
	}
	if !privacy.Holds(keys.PersonalData) || !keys.MayHandlePersonalData(privacy, false, true) {
		t.Error("a key holding personal-data does not hold it")
	}
	if (keys.Key{Permissions: []string{"personal-data:run"}}).Holds(keys.PersonalData) {
		t.Error("a word other than personal-data holds it")
	}
	if !keys.MayHandlePersonalData(keys.Key{}, true, false) || keys.MayHandlePersonalData(keys.Key{}, true, true) {
		t.Error("the dev key holds personal-data outside fakes mode, or not in it")
	}
}
