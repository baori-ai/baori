package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// beforeTheChain is the last commit before the Egret chain: the connector a rollback goes back to.
const beforeTheChain = "9305f6e4"

// stateFolders matches any naming of the folders this change writes on the state volume.
var stateFolders = regexp.MustCompile(`"(policies|sources|builds|releases)"|(policies|sources|builds|releases)/`)

// @obligation AC-62
// TestOldConnectorIgnoresStateFolders takes the connector built before this change from git, proves it still builds,
// and proves no package of this module it is built from names policies/, sources/, builds/ or releases/, so a
// rollback leaves those folders unread and applies with the single BAORI_IMAGE_KEY check as before.
func TestOldConnectorIgnoresStateFolders(t *testing.T) {
	old := t.TempDir()
	archive := exec.CommandContext(t.Context(), "git", "archive", beforeTheChain, "runtime")
	archive.Dir = filepath.Join("..", "..", "..")
	tree, err := archive.Output()
	if err != nil {
		t.Fatalf("reading the connector before the chain from git: %v", err)
	}
	untar := exec.CommandContext(t.Context(), "tar", "-x", "-C", old) //nolint:gosec // the test's own temp folder
	untar.Stdin = bytes.NewReader(tree)
	if out, err := untar.CombinedOutput(); err != nil {
		t.Fatalf("unpacking: %v %s", err, out)
	}
	runtime := filepath.Join(old, "runtime")
	binary := filepath.Join(old, "connector")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/connector") //nolint:gosec // temp folder
	build.Dir = runtime
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the connector before the chain does not build: %v %s", err, out)
	}
	format := "{{if .Module}}{{if .Module.Main}}{{.Dir}}{{end}}{{end}}"
	list := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", format, "./cmd/connector")
	list.Dir = runtime
	dirs, err := list.Output()
	if err != nil {
		t.Fatalf("listing its packages: %v", err)
	}
	for _, dir := range strings.Fields(string(dirs)) {
		namingIn(t, dir)
	}
}

// namingIn fails when a non-test Go file of dir names a state folder of the chain.
func namingIn(t *testing.T, dir string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		text, _ := os.ReadFile(file) //nolint:gosec // a file of the unpacked old tree
		if found := stateFolders.Find(text); found != nil {
			t.Fatalf("%s in the connector before the chain names %s", file, found)
		}
	}
}
