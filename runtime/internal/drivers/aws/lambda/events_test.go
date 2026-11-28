package lambda_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

// @obligation AC-15
// TestAC15EventRetriesPutsTheMaximumRetryAttemptsOnThePublishedVersion proves the asynchronous retry setting is
// written on the version named, as its Qualifier, with the number asked for.
func TestAC15EventRetriesPutsTheMaximumRetryAttemptsOnThePublishedVersion(t *testing.T) {
	fake, client := serve(t, nil)
	if err := (lambda.Client{Call: client}).EventRetries(context.Background(), "baori-acme-prod", "7", 2); err != nil {
		t.Fatal(err)
	}
	key := "PUT /2019-09-25/functions/baori-acme-prod/event-invoke-config"
	sent := fake.bodies[key]
	if len(sent) != 1 || sent[0] != `{"MaximumRetryAttempts":2}` || fake.queries[key][0] != "Qualifier=7" {
		t.Fatalf("the event invoke config sent %v with query %v", sent, fake.queries[key])
	}
}

// @obligation AC-15
// TestAC15TheSelfInvokePolicyAllowsOnlyInvokingTheFunctionsOwnARNAndVersions reads the policy back: one statement,
// one action, and two resources, exactly the ARN given and that ARN followed by ":*".
func TestAC15TheSelfInvokePolicyAllowsOnlyInvokingTheFunctionsOwnARNAndVersions(t *testing.T) {
	arn := "arn:aws:lambda:eu-west-1:123456789012:function:baori-acme-prod"
	var policy struct {
		Statement []map[string]any `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(lambda.SelfInvoke(arn)), &policy); err != nil {
		t.Fatal(err)
	}
	if len(policy.Statement) != 1 {
		t.Fatalf("the policy holds %d statements", len(policy.Statement))
	}
	got := policy.Statement[0]
	resources, _ := got["Resource"].([]any)
	if got["Action"] != "lambda:InvokeFunction" || len(resources) != 2 || resources[0] != arn ||
		resources[1] != arn+":*" || got["Effect"] != "Allow" ||
		got["Sid"] != lambda.SelfInvokeSid || len(got) != 4 {
		t.Fatalf("the statement is %v", got)
	}
}
