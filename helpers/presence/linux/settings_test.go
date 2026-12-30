package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func written(t *testing.T, path, text string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAC118TheLibraryIsNamedInAFileOnlyTheAdministratorChanges(t *testing.T) {
	folder := t.TempDir()
	owner := uint32(os.Getuid()) //nolint:gosec // A user id is never negative here.
	library := written(t, filepath.Join(folder, "piv.so"), "", 0o644)
	open := written(t, filepath.Join(folder, "open.so"), "", 0o666)
	cases := map[string]struct {
		text string
		mode os.FileMode
		says string
	}{
		"right":            {`{"library":"` + library + `"}`, 0o644, ""},
		"others may write": {`{"library":"` + library + `"}`, 0o666, "others than the administrator"},
		"relative":         {`{"library":"piv.so"}`, 0o644, "full path"},
		"unknown field":    {`{"pin":"1"}`, 0o644, "full path"},
		"open library":     {`{"library":"` + open + `"}`, 0o644, "PKCS#11 library"},
		"no library":       {`{"library":"/nonexistent/piv.so"}`, 0o644, "missing"},
	}
	for name, one := range cases {
		file := written(t, filepath.Join(folder, "settings.json"), one.text, one.mode)
		found, err := libraryFrom(file, owner)
		if one.says == "" && (err != nil || found != library) {
			t.Fatalf("%s: %q %v", name, found, err)
		}
		if one.says != "" && (err == nil || !strings.Contains(err.Error(), one.says)) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := libraryFrom(filepath.Join(folder, "none.json"), owner); err == nil {
		t.Fatal("a missing file was read")
	}
}

func TestAC118AFolderOthersCanWriteToIsNotTrusted(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "open")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	owner := uint32(os.Getuid()) //nolint:gosec // A user id is never negative here.
	file := written(t, filepath.Join(folder, "settings.json"), "{}", 0o644)
	if err := os.Chmod(folder, 0o777); err != nil { //nolint:gosec // The open folder is the case.
		t.Fatal(err)
	}
	if onlyOwnerChanges(file, owner) {
		t.Fatal("the folder is open to all")
	}
	if os.Getuid() != 0 && onlyOwnerChanges(written(t, filepath.Join(t.TempDir(), "own"), "", 0o644), 0) {
		t.Fatal("the file of a user is not the administrator's")
	}
}

func TestAC118AFIDO2KeyIsKnownByItsReportDescriptor(t *testing.T) {
	devices := t.TempDir()
	if fidoOnly(devices) || fidoOnly("[") {
		t.Fatal("no device is connected")
	}
	for name, text := range map[string]string{"hidraw0": "\x05\x01\x09\x06", "hidraw1": "\x06\xd0\xf1\x09\x01"} {
		folder := filepath.Join(devices, name, "device")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		written(t, filepath.Join(folder, "report_descriptor"), text, 0o600)
	}
	if !fidoOnly(devices) {
		t.Fatal("the second device is a FIDO2 key")
	}
}

func TestAC118AWordGivenToTheHelperSaysHowToMakeAKeyAndMakesNone(t *testing.T) {
	var out, said bytes.Buffer
	code := run([]string{"create"}, strings.NewReader(""), &out, &said, nil, time.Second)
	if code != 2 || out.Len() > 0 || !strings.Contains(said.String(), "maker's own tool") {
		t.Fatalf("exit %d, %q, %q", code, out.String(), said.String())
	}
}
