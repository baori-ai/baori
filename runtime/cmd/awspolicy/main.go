// Command awspolicy prints the scoped policy the customer grants the AWS driver, generated from the actions the driver
// calls so the policy the docs describe and the sandbox deployer holds cannot drift: go run ./cmd/awspolicy --account
// <12 digits> --repository <ECR repository ARN> --deployer <the deployer's role ARN>. It is a printer for scripts,
// not a released command; every rule lives in the driver package.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

func main() {
	account := flag.String("account", "", "the 12 digit AWS account")
	repository := flag.String("repository", "", "the ARN of the base image's ECR repository in that account")
	deployer := flag.String("deployer", "", "the ARN of the role that deploys, which simulates its own policy")
	flag.Parse()
	policy, err := driver.ScopedPolicy(*account, *repository, *deployer)
	if err != nil {
		fmt.Fprintln(os.Stderr, "awspolicy:", err)
		os.Exit(2)
	}
	fmt.Println(policy)
}
