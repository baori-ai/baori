package main

import (
	"os"
	"path/filepath"
	"testing"
)

// extraCAFlags hands a TLS-inspecting proxy's CA to the image builds when file names its PEM file, as
// scripts/docker-extra-ca.mjs does: a build context is a whole folder, so the one file is copied into a folder of the
// test first, and what lies beside it, such as a key, never reaches a build. An empty name gives no flags.
func extraCAFlags(t *testing.T, file string) []string {
	t.Helper()
	if file == "" {
		return nil
	}
	pem, err := os.ReadFile(file) //nolint:gosec // the file the developer named
	if err != nil {
		t.Fatalf("BAORI_DOCKER_EXTRA_CA cannot be read: %v", err)
	}
	alone, name := t.TempDir(), filepath.Base(file)
	if err := os.WriteFile(filepath.Join(alone, name), pem, 0o600); err != nil { //nolint:gosec // a folder of the test
		t.Fatal(err)
	}
	return []string{"--build-context", "extra-ca=" + alone, "--build-arg", "EXTRA_CA_FILE=" + name}
}

// @obligation AC-24
func TestAC24TheConnectorProofHandsABuildTheCAFileAlone(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"proxy.pem", "proxy.key"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	flags := extraCAFlags(t, filepath.Join(folder, "proxy.pem"))
	if len(flags) != 4 || flags[3] != "EXTRA_CA_FILE=proxy.pem" {
		t.Fatalf("AC-24 the flags are %v", flags)
	}
	handed, err := os.ReadDir(flags[1][len("extra-ca="):])
	if err != nil || len(handed) != 1 || handed[0].Name() != "proxy.pem" {
		t.Fatalf("AC-24 a build is handed %v (%v), want the CA file alone", handed, err)
	}
	if none := extraCAFlags(t, ""); none != nil {
		t.Errorf("AC-24 with no CA named the flags are %v", none)
	}
}
