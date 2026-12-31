package main

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

const (
	account      = "123456789012"
	accountFlag  = "--account"
	boundaryFlag = "--boundary"
)

// TestAC10AwspolicyPrintsTheBoundaryFilledWithTheAccount prints the boundary with --boundary, the same document the
// driver generates for the account, and the scoped policy without it, both filled with the account (FR-5).
func TestAC10AwspolicyPrintsTheBoundaryFilledWithTheAccount(t *testing.T) {
	want, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{accountFlag, account, boundaryFlag}, &out, &errs); code != 0 {
		t.Fatalf("AC-10 --boundary exited %d: %s", code, errs.String())
	}
	if strings.TrimSpace(out.String()) != want || !strings.Contains(want, account) {
		t.Fatalf("AC-10 --boundary printed %q, want the boundary for %s", out.String(), account)
	}
	out.Reset()
	repository := "arn:aws:ecr:us-east-1:" + account + ":repository/base"
	deployer := "arn:aws:iam::" + account + ":role/sandbox-deployer"
	args := []string{accountFlag, account, "--repository", repository, "--deployer", deployer}
	if code := run(args, &out, &errs); code != 0 || !strings.Contains(out.String(), driver.BoundaryARN(account)) {
		t.Fatalf("AC-10 the scoped policy exited %d: %s %s", code, out.String(), errs.String())
	}
	if code := run([]string{accountFlag, "*", boundaryFlag}, &out, &errs); code != 2 {
		t.Fatalf("AC-10 a boundary outside an account exited %d", code)
	}
}

// @obligation AC-30
// TestAC30TheGuidePrintsTheBoundaryPolicyThisCommandGives holds the policy a person copies from the AWS guide to the
// output of --boundary, statement for statement. It opens the guide through a link inside this module, as Go's test
// cache follows no file outside it and would answer for a changed guide with the old result.
func TestAC30TheGuidePrintsTheBoundaryPolicyThisCommandGives(t *testing.T) {
	guide, err := os.ReadFile("testdata/aws-guide.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(guide), "\n### Permissions boundary\n")
	_, block, _ := strings.Cut(section, "\n```json\n")
	printed, _, found := strings.Cut(block, "\n```\n")
	if !found {
		t.Fatal("AC-30 the guide prints no policy under Permissions boundary")
	}
	var out, problem bytes.Buffer
	if code := run([]string{accountFlag, account, boundaryFlag}, &out, &problem); code != 0 {
		t.Fatalf("AC-30 the command ended %d: %s", code, problem.String())
	}
	var want, got any
	if err := json.Unmarshal(out.Bytes(), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(strings.ReplaceAll(printed, "<account>", account)), &got); err != nil {
		t.Fatalf("AC-30 the policy in the guide is no JSON: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("AC-30 docs/drivers/aws.md prints another boundary than --boundary gives:\n%s\nwant\n%s",
			printed, out.String())
	}
}
