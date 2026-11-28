package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

const (
	account     = "123456789012"
	accountFlag = "--account"
)

// TestAC10AwspolicyPrintsTheBoundaryFilledWithTheAccount prints the boundary with --boundary, the same document the
// driver generates for the account, and the scoped policy without it, both filled with the account (FR-5).
func TestAC10AwspolicyPrintsTheBoundaryFilledWithTheAccount(t *testing.T) {
	want, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{accountFlag, account, "--boundary"}, &out, &errs); code != 0 {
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
	if code := run([]string{accountFlag, "*", "--boundary"}, &out, &errs); code != 2 {
		t.Fatalf("AC-10 a boundary outside an account exited %d", code)
	}
}
