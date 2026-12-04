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

// beforeTheChain is the last commit on main before the Egret chain: the connector a rollback goes back to. It is main's
// rebased copy of 99cbc527, which no branch on the remote holds, with the same connector tree.
const beforeTheChain = "9305f6e4"

// stateFolders matches any naming of the folders this change writes on the state volume.
var stateFolders = regexp.MustCompile(`"(policies|sources|builds|releases)"|(policies|sources|builds|releases)/`)

// @obligation AC-62
// TestOldConnectorIgnoresStateFolders takes the connector built before this change from git, proves it still builds,
// and proves no package of this module it is built from names policies/, sources/, builds/ or releases/, so a
// rollback leaves those folders unread and applies with the single BAORI_IMAGE_KEY check as before.
func TestOldConnectorIgnoresStateFolders(t *testing.T) {
	old := t.TempDir()
	root := filepath.Join("..", "..", "..")
	theChainCommitIsHere(t, root)
	archive := exec.CommandContext(t.Context(), "git", "archive", beforeTheChain, "runtime")
	archive.Dir = root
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

// theChainCommitIsHere fails, saying how to fix it, when the clone at root lacks the commit before the chain, as a
// shallow checkout does.
func theChainCommitIsHere(t *testing.T, root string) {
	t.Helper()
	check := exec.CommandContext(t.Context(), "git", "cat-file", "-e", beforeTheChain+"^{commit}")
	check.Dir = root
	if check.Run() == nil {
		return
	}
	shallow := exec.CommandContext(t.Context(), "git", "rev-parse", "--is-shallow-repository")
	shallow.Dir = root
	answer, _ := shallow.Output()
	t.Fatalf("commit %s, the connector before the chain, is not in this clone (shallow: %s); check out the full "+
		"history (actions/checkout with fetch-depth: 0, or git fetch --unshallow) and run again",
		beforeTheChain, strings.TrimSpace(string(answer)))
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
