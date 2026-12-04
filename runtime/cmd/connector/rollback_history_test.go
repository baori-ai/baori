package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// jobHead is the line that opens one job under jobs: in a workflow.
var jobHead = regexp.MustCompile(`(?m)^  ([A-Za-z0-9_-]+):\s*$`)

// fullHistory is a checkout of every commit.
var fullHistory = regexp.MustCompile(`(?m)^\s+fetch-depth:\s*0\s*$`)

// jobsOf splits a workflow's jobs: section into each job's text by its name.
func jobsOf(workflow string) map[string]string {
	_, section, found := strings.Cut(workflow, "\njobs:\n")
	jobs := map[string]string{}
	if !found {
		return jobs
	}
	heads := jobHead.FindAllStringSubmatchIndex(section, -1)
	for i, head := range heads {
		end := len(section)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		jobs[section[head[2]:head[3]]] = section[head[0]:end]
	}
	return jobs
}

// @obligation AC-62
// TestAC62EveryGoSuiteJobChecksOutTheChainHistory proves every CI job that runs the Go suite, alone or inside the
// Docker proofs, checks out the full history, so TestOldConnectorIgnoresStateFolders can read the connector before
// the chain: a shallow checkout lacks that commit and failed the go-tests job with git's exit status 128.
func TestAC62EveryGoSuiteJobChecksOutTheChainHistory(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", ".github", "workflows", "*.yml"))
	suites := 0
	for _, file := range files {
		text, err := os.ReadFile(file) //nolint:gosec // a workflow of this repository
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		for name, job := range jobsOf(string(text)) {
			if !strings.Contains(job, "npm run test:go") && !strings.Contains(job, "npm run test:dockerproofs") {
				continue
			}
			suites++
			if !fullHistory.MatchString(job) {
				t.Errorf("%s job %s runs the Go suite on a shallow checkout; give its actions/checkout "+
					"fetch-depth: 0", filepath.Base(file), name)
			}
		}
	}
	if suites == 0 {
		t.Fatal("no workflow job runs the Go suite; the guard reads the wrong folder")
	}
}

// TestJobsOfSplitsEachJob proves the workflow reader gives each job its own steps.
func TestJobsOfSplitsEachJob(t *testing.T) {
	jobs := jobsOf("name: x\non: push\njobs:\n  one:\n    steps:\n      - run: a\n  two:\n    steps:\n" +
		"      - uses: actions/checkout@v4\n        with:\n          fetch-depth: 0\n")
	if len(jobs) != 2 || strings.Contains(jobs["one"], "fetch-depth") || !fullHistory.MatchString(jobs["two"]) {
		t.Fatalf("got %q", jobs)
	}
	if len(jobsOf("name: none\n")) != 0 {
		t.Fatal("a workflow with no jobs gave some")
	}
}

// @obligation AC-62
// TestAC62TheChainCommitIsInThisBranchsHistory proves the commit TestOldConnectorIgnoresStateFolders reads is an
// ancestor of the checked-out head, so every full clone holds it: a commit kept only on a local or deleted branch
// passed on one laptop and failed the go-tests job on every runner.
func TestAC62TheChainCommitIsInThisBranchsHistory(t *testing.T) {
	theChainCommitIsHere(t, filepath.Join("..", "..", ".."))
	ancestor := exec.CommandContext(t.Context(), "git", "merge-base", "--is-ancestor", beforeTheChain, "HEAD")
	ancestor.Dir = filepath.Join("..", "..", "..")
	if err := ancestor.Run(); err != nil {
		t.Fatalf("commit %s is not in the history of HEAD (%v); pick the commit on main before the chain",
			beforeTheChain, err)
	}
}
