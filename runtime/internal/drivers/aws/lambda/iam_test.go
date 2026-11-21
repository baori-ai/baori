package lambda_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

func TestRolesAreCreatedOnceWithTheirTagsAndPolicy(t *testing.T) {
	fake, client := serve(t, map[string][]reply{
		"CreateRole": {
			{status: 200, body: `<R><CreateRoleResult><Role><Arn>arn:r</Arn></Role></CreateRoleResult></R>`},
			{status: 409, body: `<ErrorResponse><Error><Code>EntityAlreadyExists</Code></Error></ErrorResponse>`},
		},
		"GetRole":       {{status: 200, body: `<R><GetRoleResult><Role><Arn>arn:r</Arn></Role></GetRoleResult></R>`}},
		"PutRolePolicy": {{status: 200, body: `<R/>`}},
		"ListRoleTags": {{status: 200, body: `<R><ListRoleTagsResult><Tags><member><Key>owner</Key><Value>acme</Value>` +
			`</member></Tags></ListRoleTagsResult></R>`}},
	})
	identity := lambda.IAM{IAM: client, STS: client}
	ctx := context.Background()
	for range 2 {
		arn, err := identity.Role(ctx, "baori-runtime-eu-west-1", "lambda.amazonaws.com", `{}`,
			map[string]string{"b": "2", "a": "1"})
		if err != nil || arn != "arn:r" {
			t.Fatalf("the role gave %q %v", arn, err)
		}
	}
	sent := fake.bodies["CreateRole"][0]
	if !strings.Contains(sent, "Tags.member.1.Key=a") || !strings.Contains(sent, "lambda.amazonaws.com") {
		t.Fatalf("the create sent %s", sent)
	}
	if tags, err := identity.RoleTags(ctx, "r"); err != nil || tags["owner"] != "acme" {
		t.Fatalf("the tags read %v %v", tags, err)
	}
	var trust map[string]any
	if err := json.Unmarshal([]byte(lambda.Trust("scheduler.amazonaws.com")), &trust); err != nil ||
		!strings.Contains(lambda.Trust("scheduler.amazonaws.com"), `"Service":"scheduler.amazonaws.com"`) {
		t.Fatal("the trust policy names another service")
	}
}

func TestTheAccessCheckSimulatesEveryAction(t *testing.T) {
	_, client := serve(t, map[string][]reply{
		"GetCallerIdentity": {{
			status: 200,
			body:   `<R><GetCallerIdentityResult><Arn>arn:u</Arn></GetCallerIdentityResult></R>`,
		}},
		"SimulatePrincipalPolicy": {{status: 200, body: `<R><SimulatePrincipalPolicyResult><EvaluationResults>` +
			`<member><EvalActionName>a:One</EvalActionName><EvalDecision>allowed</EvalDecision></member>` +
			`<member><EvalActionName>a:Two</EvalActionName><EvalDecision>implicitDeny</EvalDecision></member>` +
			`</EvaluationResults></SimulatePrincipalPolicyResult></R>`}},
	})
	identity := lambda.IAM{IAM: client, STS: client}
	if who, err := identity.Caller(context.Background()); who != "arn:u" || err != nil {
		t.Fatalf("the caller is %q %v", who, err)
	}
	denied, err := identity.Denied(context.Background(), "arn:u", []string{"a:One", "a:Two", "a:Three"})
	if err != nil || strings.Join(denied, ",") != "a:Two,a:Three" {
		t.Fatalf("the denied actions are %v %v", denied, err)
	}
}

func TestIdentityCallsReportRefusalsAndBadAnswers(t *testing.T) {
	_, client := serve(t, map[string][]reply{
		"CreateRole": {{status: 403}}, "ListRoleTags": {{status: 403}}, "SimulatePrincipalPolicy": {{status: 403}},
		"GetCallerIdentity": {{status: 200, body: `<<`}},
	})
	identity := lambda.IAM{IAM: client, STS: client}
	ctx := context.Background()
	_, roleErr := identity.Role(ctx, "r", "s", "{}", nil)
	_, tagsErr := identity.RoleTags(ctx, "r")
	_, deniedErr := identity.Denied(ctx, "arn", []string{"x"})
	_, callerErr := identity.Caller(ctx)
	for _, err := range []error{roleErr, tagsErr, deniedErr, callerErr} {
		if err == nil {
			t.Fatal("a refused identity call went unnoticed")
		}
	}
}
