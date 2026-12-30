package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// cliArgsKey carries the argument list baori deploy builds, as a JSON array, from the Node test
// (packages/baori/test/cli-deploy-aws-args.test.ts) that runs this test.
const cliArgsKey = "BAORI_DEPLOY_CLI_ARGS"

// parsedMark starts the one line this test prints with the flags it read, which the Node test reads back.
const parsedMark = "baori-deploy-parsed "

// TestTheCLIArgumentListParses runs the argument list baori deploy builds through this command's own flag parser and
// prints the flags it read. Run alone, it parses a complete --target aws list in the form the CLI builds it.
func TestTheCLIArgumentListParses(t *testing.T) {
	raw := os.Getenv(cliArgsKey)
	if raw == "" {
		raw = `["--target","aws","--environment","production","--account","123456789012",` +
			`"--region","eu-west-3","--credentials","env:SANDBOX_","--estimate"]`
	}
	var args []string
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		t.Fatalf("%s is not a JSON list of arguments: %v", cliArgsKey, err)
	}
	f, err := parse(args)
	if err != nil {
		t.Fatalf("the deploy command refused the CLI's arguments: %v", err)
	}
	if f.Target == "aws" && (f.Account == "" || f.Region == "" || f.Credentials == "") {
		t.Fatalf("an aws deploy was parsed with no account, region or credentials: %+v", f)
	}
	out, _ := json.Marshal(map[string]any{
		"Target": f.Target, "Account": f.Account, "Region": f.Region, "Credentials": f.Credentials,
		"State": f.State, "Estimate": f.Estimate, "FirstPolicyDigest": f.FirstPolicyDigest,
		"Lanes": f.Lanes, "Reserved": f.Reserved, "MemoryMB": f.MemoryMB,
		"Application": f.Application, "Owner": f.Owner, "Claim": f.Claim,
	})
	fmt.Println(parsedMark + string(out))
}

// TestAC2EF04TheImagePayloadAndSignatureFlagsAreUnknown keeps its EF-04 title. Since the agent image change (OQ1),
// --image is a flag again, but only as repository@sha256:<64 hex> with --image-payload, --image-signature and
// --image-key, proven by TestAC3ASignedAgentImageThatDoesNotMatchThePinOrKeyIsRefusedBeforeCreateFunction; a bare
// --image value is still refused at the flags, and --payload and --signature stay unknown flags.
//
// @obligation AC-2 EF-04
func TestAC2EF04TheImagePayloadAndSignatureFlagsAreUnknown(t *testing.T) {
	b := newBench(t)
	for _, flag := range []string{"--image", "--payload", "--signature"} {
		if _, err := parse([]string{flag, "x"}); err == nil {
			t.Fatalf("deploy still parses %s", flag)
		}
		result, code, _ := b.run(t, b.args(flag, "x"))
		if code == 0 || result.Code != CodeBadFlag || result.Step != StepFlags {
			t.Fatalf("%s gave %d %+v, want a refused unknown flag", flag, code, result)
		}
	}
	if len(b.seen()) != 0 {
		t.Fatalf("a refused flag touched the engine: %v", b.seen())
	}
}
