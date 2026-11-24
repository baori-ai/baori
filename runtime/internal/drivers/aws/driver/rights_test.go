package driver_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

// TestAC1NeededHoldsEveryRightTheDriverCallsAndNoOther pins the rights the sandbox run found missing, and keeps out
// every right the driver never calls, so a customer granting exactly Needed() can deploy and grants nothing more.
func TestAC1NeededHoldsEveryRightTheDriverCallsAndNoOther(t *testing.T) {
	needed := driver.Needed()
	for _, tc := range []struct {
		name   string
		action string
		want   bool
	}{
		{"CreateRole sends tags", "iam:TagRole", true},
		{"Lambda pulls the image as the caller", "ecr:BatchGetImage", true},
		{"Lambda reads the image layers as the caller", "ecr:GetDownloadUrlForLayer", true},
		{"Lambda reads the repository policy as the caller", "ecr:GetRepositoryPolicy", true},
		{"Lambda adds its own pull statement as the caller", "ecr:SetRepositoryPolicy", true},
		{"a stage is created with tags", "apigateway:TagResource", true},
		{"the role and its policy are created", "iam:CreateRole", true},
		{"a function address set wrong is set back to IAM and streaming", "lambda:UpdateFunctionUrlConfig", true},
		{"only the A3 sandbox test reads account settings", "lambda:GetAccountSettings", false},
		{"no alias is deleted", "lambda:DeleteAlias", false},
		{"no function address is deleted", "lambda:DeleteFunctionUrlConfig", false},
		{"no permission is removed", "lambda:RemovePermission", false},
		{"no function tags are read", "lambda:ListTags", false},
		{"no provisioned copies are read", "lambda:GetProvisionedConcurrencyConfig", false},
		{"no role is deleted", "iam:DeleteRole", false},
		{"no role policy is deleted", "iam:DeleteRolePolicy", false},
		{"no schedule is read", "scheduler:GetSchedule", false},
		{"no schedules are listed", "scheduler:ListSchedules", false},
		{"no bucket tags are read", "s3:GetBucketTagging", false},
		{"the function writes its own log group", "logs:CreateLogGroup", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := slices.Contains(needed, tc.action); got != tc.want {
				t.Fatalf("Needed() holds %s: got %v, want %v", tc.action, got, tc.want)
			}
		})
	}
	sorted := slices.Clone(needed)
	slices.Sort(sorted)
	if got, want := len(slices.Compact(sorted)), len(needed); got != want {
		t.Fatalf("Needed() has a duplicate: got %d distinct, want %d", got, want)
	}
}

type policyStatement struct {
	Action   any `json:"Action"`
	Resource any `json:"Resource"`
}

func listOf(value any) []string {
	switch held := value.(type) {
	case string:
		return []string{held}
	case []any:
		out := make([]string, 0, len(held))
		for _, item := range held {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

// logsStatement fails on any ECR right and gives the actions and resources of the statement that writes log events.
func logsStatement(t *testing.T, statements []policyStatement) (actions, resources []string) {
	t.Helper()
	for _, statement := range statements {
		held := listOf(statement.Action)
		for _, action := range held {
			if strings.HasPrefix(action, "ecr:") {
				t.Fatalf("the runtime role holds %s", action)
			}
		}
		if slices.Contains(held, "logs:PutLogEvents") {
			actions, resources = held, listOf(statement.Resource)
		}
	}
	return actions, resources
}

// TestAC2TheRuntimeRoleWritesOnlyItsOwnLogGroupsAndPullsNoImage reads the policy CreateLocation writes on the role
// the function runs as: the logs statement covers only the baori- log groups and their streams, may create the group,
// and the role holds no ECR right, since Lambda pulls the image with the deployer's rights.
func TestAC2TheRuntimeRoleWritesOnlyItsOwnLogGroupsAndPullsNoImage(t *testing.T) {
	fake := newFakeAWS(t)
	if _, _, err := attached(t, fake); err != nil {
		t.Fatal(err)
	}
	var policy struct {
		Statement []policyStatement `json:"Statement"`
	}
	document := fake.policies["baori-runtime-"+region]
	if err := json.Unmarshal([]byte(document), &policy); err != nil {
		t.Fatalf("the runtime policy %q is not JSON: %v", document, err)
	}
	groups := "arn:aws:logs:" + region + ":" + account + ":log-group:/aws/lambda/baori-*"
	logs, resources := logsStatement(t, policy.Statement)
	if want := []string{groups, groups + ":*"}; !slices.Equal(resources, want) {
		t.Fatalf("the logs resources: got %v, want %v", resources, want)
	}
	for _, want := range []string{"logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"} {
		if !slices.Contains(logs, want) {
			t.Fatalf("the logs statement %v lacks %s", logs, want)
		}
	}
}
