package licence_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// TestTheShippedKeysAreEmptyAndRefuse reads keys.json as shipped: Momo is listed with every value empty, so a guard
// with no test keys refuses every licence with licence_key_unset and a next step.
func TestTheShippedKeysAreEmptyAndRefuse(t *testing.T) {
	raw, err := os.ReadFile("keys.json")
	var file licence.KeyFile
	if err != nil || json.Unmarshal(raw, &file) != nil {
		t.Fatalf("keys.json does not read: %v", err)
	}
	for agent, entry := range file.Keys {
		if entry.KeyID != "" || entry.PublicKey != "" {
			t.Errorf("keys.json ships a value for %s; ship it empty", agent)
		}
	}
	kit := licencetest.New(t, licence.Momo)
	dir := kit.Hold(t, t.TempDir(), kit.Licence(noon().Add(-days), licence.AccountOpen))
	got := licence.Of(func(name string) string { return map[string]string{licence.LicenceDir: dir}[name] }, false).
		Check(context.Background(), noon())
	if got.Run || got.Reason != licence.ReasonKeyUnset || !strings.Contains(got.Next, "deploy-pin.mjs fill") {
		t.Fatalf("the shipped keys gave %+v, want %s", got, licence.ReasonKeyUnset)
	}
}

// @obligation AC-71
// TestAc71OnlyStoreAgentsReadALicence builds a check for Momo, which keys.json lists, and none for the customer's own
// agent, so the customer's own agents never read a licence.
func TestAc71OnlyStoreAgentsReadALicence(t *testing.T) {
	if _, ok := licence.For(licence.Momo, nil, false); !ok {
		t.Error("Momo, a store agent, has no licence check")
	}
	if _, ok := licence.For("refund", nil, false); ok {
		t.Error("the customer's own agent reads a licence")
	}
}

// @obligation AC-71
// TestAc71AReversedClosedAccountRenewsAtOnce holds a closed licence, then the one Egret issues when the account is
// reopened: the check stops Momo, asks for a renewal at once, and runs it again as soon as the new licence is held.
func TestAc71AReversedClosedAccountRenewsAtOnce(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon().Add(-days), licence.AccountClosed))
	checker, ok := licence.For(licence.Momo, kit.Env(t, dir), false)
	if !ok {
		t.Fatal("Momo has no licence check")
	}
	if got := checker.Check(context.Background(), noon()); got.Run || !got.RenewNow {
		t.Fatalf("a closed account gave %+v", got)
	}
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountOpen))
	if got := checker.Momo(context.Background(), noon()); !got.Allowed || got.Reason != learning.GrantGranted {
		t.Fatalf("the reopened account gave %+v", got)
	}
}

// failing is a source that cannot answer.
type failing struct{}

func (failing) Licence(context.Context, string) ([]byte, bool, error) {
	return nil, false, errors.New("the folder cannot be read")
}

// TestTheCheckFailsClosedWithoutALicence refuses with licence_missing when no folder is set, no file is held or the
// source cannot answer, and lets Momo run under baori dev only.
func TestTheCheckFailsClosedWithoutALicence(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	empty := kit.Env(t, t.TempDir())
	unset := func(name string) string { return map[string]string{licence.TestKeys: kit.KeysJSON(t)}[name] }
	for name, checker := range map[string]licence.Checker{
		"no folder":           licence.Of(unset, false),
		"no file":             licence.Of(empty, false),
		"a source that fails": {Agent: licence.Momo, Keys: kit.Keys(t), Source: failing{}},
		"no source":           {Agent: licence.Momo, Keys: kit.Keys(t)},
	} {
		if got := checker.Check(context.Background(), noon()); got.Run || got.Reason != licence.ReasonMissing {
			t.Errorf("%s: gave %+v, want %s", name, got, licence.ReasonMissing)
		}
	}
	if got := licence.Of(empty, true).Momo(context.Background(), noon()); !got.Allowed || got.Reason != learning.GrantDev {
		t.Errorf("baori dev gave %+v, want dev", got)
	}
	if got := licence.Of(nil, true).Momo(context.Background(), noon()); got.Reason != learning.GrantDev {
		t.Errorf("baori dev with no settings gave %+v, want dev", got)
	}
}

// TestTheFolderReadsOnlyAnAgentsOwnFile refuses a name that is not an agent's and a file too large to be a licence.
func TestTheFolderReadsOnlyAnAgentsOwnFile(t *testing.T) {
	dir := t.TempDir()
	folder := licence.Folder{Dir: dir}
	if _, _, err := folder.Licence(context.Background(), "../momo"); err == nil {
		t.Error("a name reaching outside the folder was read")
	}
	if err := os.WriteFile(filepath.Join(dir, "momo.json"), make([]byte, 65<<10), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := folder.Licence(context.Background(), licence.Momo); err == nil {
		t.Error("a file too large to be a licence was read")
	}
	if err := os.Mkdir(filepath.Join(dir, "scout.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := folder.Licence(context.Background(), "scout"); err == nil {
		t.Error("a folder in place of a licence file was read")
	}
	gone := licence.Folder{Dir: filepath.Join(dir, "gone")}
	if _, found, err := gone.Licence(context.Background(), licence.Momo); found || err != nil {
		t.Errorf("a folder that does not exist gave found %v (%v)", found, err)
	}
	if got := licence.FolderFrom(nil); got.Dir != "" {
		t.Errorf("no settings named the folder %s", got.Dir)
	}
}

// TestAKeyThatDoesNotFitRefuses refuses with licence_key_unset a key entry that does not parse or does not fit its
// scheme, and a key file that does not read.
func TestAKeyThatDoesNotFitRefuses(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	envelope := kit.Sign(t, kit.Licence(noon(), licence.AccountOpen))
	for name, mutate := range map[string]func(*licence.KeyEntry){
		"a key that is not base64":  func(e *licence.KeyEntry) { e.PublicKey = "not base64!" },
		"a key that is not a key":   func(e *licence.KeyEntry) { e.PublicKey = "AAAA" },
		"a key of the wrong scheme": func(e *licence.KeyEntry) { e.Scheme = "rsa-pss-sha256" },
	} {
		keys := kit.Keys(t)
		entry := keys.Keys[licence.Momo]
		mutate(&entry)
		keys.Keys[licence.Momo] = entry
		if got := licence.Verify(keys, licence.Momo, envelope, noon()); got.Reason != licence.ReasonKeyUnset {
			t.Errorf("%s: gave %+v", name, got)
		}
	}
	broken := func(name string) string { return map[string]string{licence.TestKeys: "{"}[name] }
	if _, ok := licence.For(licence.Momo, broken, false); ok {
		t.Error("a key file that does not read still listed Momo")
	}
}

// TestALicenceWithNoMomoKeyOrNoLicenceShapeRefuses refuses Momo when the key file lists only another store agent,
// a signed payload that is not a licence, and shows both notices when a problem account also missed its renewal.
func TestALicenceWithNoMomoKeyOrNoLicenceShapeRefuses(t *testing.T) {
	scout := licencetest.New(t, "scout")
	if got := licence.Of(scout.Env(t, t.TempDir()), false).Check(context.Background(), noon()); got.Reason !=
		licence.ReasonKeyUnset {
		t.Errorf("a key file without Momo gave %+v", got)
	}
	kit := licencetest.New(t, licence.Momo)
	notLicence := kit.Licence(noon(), licence.AccountOpen)
	notLicence.DocType = "baori.other"
	got := licence.Verify(kit.Keys(t), licence.Momo, kit.Sign(t, notLicence), noon())
	if got.Reason != licence.ReasonShape {
		t.Errorf("a signed payload that is not a licence gave %+v", got)
	}
	both := licence.Verify(kit.Keys(t), licence.Momo,
		kit.Sign(t, kit.Licence(noon().Add(-8*days), licence.AccountProblem)), noon())
	if !both.Run || !strings.Contains(both.Notice, "not renewed") || !strings.Contains(both.Notice, "problem") {
		t.Errorf("a problem account past its renewal gave %+v", both)
	}
}
