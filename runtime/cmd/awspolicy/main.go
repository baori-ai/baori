// Command awspolicy prints the scoped policy the customer grants the AWS driver, generated from the actions the driver
// calls so the policy the docs describe and the sandbox deployer holds cannot drift: go run ./cmd/awspolicy --account
// <12 digits> --repository <ECR repository ARN> --deployer <the deployer's role ARN>. With --boundary it prints the
// baori-boundary permissions boundary policy for the account instead, the one the cloud account owner creates (FR-5).
// It is a printer for scripts, not a released command; every rule lives in the driver package.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run prints the scoped policy, or the boundary policy with --boundary, both filled with the account, and gives the
// exit code: 2 when a flag or the policy is wrong.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("awspolicy", flag.ContinueOnError)
	flags.SetOutput(stderr)
	account := flags.String("account", "", "the 12 digit AWS account")
	repository := flags.String("repository", "", "the ARN of the base image's ECR repository in that account")
	deployer := flags.String("deployer", "", "the ARN of the role that deploys, which simulates its own policy")
	boundary := flags.Bool("boundary", false, "print the baori-boundary permissions boundary policy for the account")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	policy, err := printed(*account, *repository, *deployer, *boundary)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "awspolicy:", err)
		return 2
	}
	_, _ = fmt.Fprintln(stdout, policy)
	return 0
}

func printed(account, repository, deployer string, boundary bool) (string, error) {
	if boundary {
		return driver.BoundaryPolicy(account)
	}
	return driver.ScopedPolicy(account, repository, deployer)
}
