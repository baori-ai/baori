package secretfile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/secretfile"
)

const (
	secretValue   = "s3cret-value-never-shown"
	enrolCodeFile = "BAORI_ENROL_CODE_FILE"
	eraseSaltFile = "BAORI_ERASE_SALT_FILE"
)

func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustRefuse(t *testing.T, err error, want ...string) string {
	t.Helper()
	if err == nil {
		t.Fatal("the start was not refused")
	}
	message := err.Error()
	for _, part := range want {
		if !strings.Contains(message, part) {
			t.Errorf("the refusal %q does not name %q", message, part)
		}
	}
	if strings.Contains(message, secretValue) {
		t.Errorf("the refusal %q shows a secret value", message)
	}
	return message
}

// TestAC7EveryBadSecretFileIsNamedInOneRefusalAndNoValue (AC-7): a missing path, a folder, an unreadable file and an
// empty file each stop the start, all in one message that names every key and path and never a file's contents.
func TestAC7EveryBadSecretFileIsNamedInOneRefusalAndNoValue(t *testing.T) {
	dir := t.TempDir()
	locked := writeFile(t, dir, "locked", secretValue)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		enrolCodeFile:                   filepath.Join(dir, "missing"),
		"BAORI_EGRET_CA_FILE":           dir,
		"BAORI_GUARD_API_KEY_FILE":      writeFile(t, dir, "empty", " \n"),
		"BAORI_EGRET_DOCUMENT_KEY_FILE": writeFile(t, dir, "good", secretValue),
	}
	want := []string{
		enrolCodeFile, filepath.Join(dir, "missing"), "does not exist",
		"BAORI_EGRET_CA_FILE", "is a folder", "BAORI_GUARD_API_KEY_FILE", "is empty",
	}
	if _, err := os.ReadFile(filepath.Clean(locked)); err != nil {
		values["BAORI_IMAGE_KEY_FILE"] = locked
		want = append(want, "BAORI_IMAGE_KEY_FILE", locked, "cannot be read")
	}
	message := mustRefuse(t, secretfile.Check(envOf(values)), want...)
	if strings.Contains(message, "BAORI_EGRET_DOCUMENT_KEY") {
		t.Errorf("a readable secret file was refused: %q", message)
	}
	if strings.Count(message, "the connector cannot start") != 1 {
		t.Errorf("the refusals are not in one message: %q", message)
	}
}

// TestAC7ReadableFilesAndPlainSettingsStart (AC-7): readable files and plain settings pass, and Value reads the trimmed
// file contents.
func TestAC7ReadableFilesAndPlainSettingsStart(t *testing.T) {
	dir := t.TempDir()
	values := map[string]string{
		enrolCodeFile:    writeFile(t, dir, "code", "  code-1\n"),
		"BAORI_EGRET_CA": "plain",
	}
	if err := secretfile.Check(envOf(values)); err != nil {
		t.Fatalf("a good start was refused: %v", err)
	}
	if got := secretfile.Value(envOf(values), "BAORI_ENROL_CODE"); got != "code-1" {
		t.Errorf("Value read %q", got)
	}
	if got := egret.Secret(envOf(values), "BAORI_EGRET_CA"); got != "plain" {
		t.Errorf("egret.Secret read %q", got)
	}
	if secretfile.Check(envOf(nil)) != nil {
		t.Error("no secret settings at all was refused")
	}
}

// TestAC7TheConnectorStopsBeforeWire (AC-7): egret.Serve runs the check before wire, so a bad secret file never reaches
// the wiring or road_start.
func TestAC7TheConnectorStopsBeforeWire(t *testing.T) {
	dir := t.TempDir()
	values := map[string]string{
		"BAORI_EGRET_ADDR": "https://egret.example", "BAORI_ENROL_CODE": "code",
		"BAORI_CONNECTOR_STATE": filepath.Join(dir, "state.json"),
		eraseSaltFile:           filepath.Join(dir, "missing"),
	}
	wired := false
	err := egret.Serve(envOf(values), func(egret.Settings) (egret.Parts, error) {
		wired = true
		return egret.Parts{}, nil
	})
	mustRefuse(t, err, eraseSaltFile)
	if wired {
		t.Error("wire ran although a secret file was missing")
	}
}

// TestAC8EraseSaltHonoursItsFileForm (AC-8): BAORI_ERASE_SALT is a listed secret, read from its file, and an
// unreadable salt file refuses start naming BAORI_ERASE_SALT.
func TestAC8EraseSaltHonoursItsFileForm(t *testing.T) {
	dir := t.TempDir()
	good := envOf(map[string]string{eraseSaltFile: writeFile(t, dir, "salt", secretValue+"\n")})
	if err := secretfile.Check(good); err != nil {
		t.Fatalf("a readable salt file was refused: %v", err)
	}
	if got := egret.Secret(good, "BAORI_ERASE_SALT"); got != secretValue {
		t.Errorf("the salt read %q", got)
	}
	bad := envOf(map[string]string{eraseSaltFile: filepath.Join(dir, "gone")})
	mustRefuse(t, secretfile.Check(bad), "BAORI_ERASE_SALT")
}

// TestAC30ASecretGivenTwiceRefusesStart (AC-30): a secret set both directly and as _FILE refuses start naming the
// setting, and neither value shows.
func TestAC30ASecretGivenTwiceRefusesStart(t *testing.T) {
	dir := t.TempDir()
	values := map[string]string{
		"BAORI_IMAGE_KEY":      secretValue,
		"BAORI_IMAGE_KEY_FILE": writeFile(t, dir, "key", secretValue),
	}
	mustRefuse(t, secretfile.Check(envOf(values)), "BAORI_IMAGE_KEY is set both directly and as BAORI_IMAGE_KEY_FILE")
}

// TestAC31TheRoleAndExternalIDAreSetTogether (AC-31): one of BAORI_LOCATION_ROLE_ARN and BAORI_LOCATION_EXTERNAL_ID
// without the other refuses start naming the missing key; both honour _FILE.
func TestAC31TheRoleAndExternalIDAreSetTogether(t *testing.T) {
	dir := t.TempDir()
	role := writeFile(t, dir, "role", "arn:aws:iam::123456789012:role/baori")
	external := writeFile(t, dir, "external", secretValue)
	onlyRole := envOf(map[string]string{"BAORI_LOCATION_ROLE_ARN": "arn:aws:iam::123456789012:role/baori"})
	mustRefuse(t, secretfile.Check(onlyRole), "BAORI_LOCATION_EXTERNAL_ID is missing")
	onlyExternal := envOf(map[string]string{"BAORI_LOCATION_EXTERNAL_ID_FILE": external})
	mustRefuse(t, secretfile.Check(onlyExternal), "BAORI_LOCATION_ROLE_ARN is missing")
	both := envOf(map[string]string{
		"BAORI_LOCATION_ROLE_ARN_FILE": role, "BAORI_LOCATION_EXTERNAL_ID_FILE": external,
	})
	if err := secretfile.Check(both); err != nil {
		t.Fatalf("both role settings as files were refused: %v", err)
	}
	if got := secretfile.Value(both, "BAORI_LOCATION_EXTERNAL_ID"); got != secretValue {
		t.Errorf("the external id read %q", got)
	}
}
