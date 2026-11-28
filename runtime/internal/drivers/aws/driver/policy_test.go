package driver_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

const (
	policyAccount    = "123456789012"
	policyRepository = "arn:aws:ecr:eu-west-3:123456789012:repository/baori-runtime"
	policyDeployer   = "arn:aws:iam::123456789012:role/sandbox-deployer"
	baoriRoles       = "arn:aws:iam::123456789012:role/baori-*"
)

func scoped(t *testing.T) driver.PolicyDocument {
	t.Helper()
	text, err := driver.ScopedPolicy(policyAccount, policyRepository, policyDeployer)
	if err != nil {
		t.Fatal(err)
	}
	var document driver.PolicyDocument
	if err := json.Unmarshal([]byte(text), &document); err != nil {
		t.Fatalf("the policy %q is not JSON: %v", text, err)
	}
	return document
}

// statementOf gives the one statement that grants action, failing when none or more than one does.
func statementOf(t *testing.T, document driver.PolicyDocument, action string) driver.PolicyStatement {
	t.Helper()
	var found []driver.PolicyStatement
	for _, statement := range document.Statement {
		if slices.Contains(statement.Action, action) {
			found = append(found, statement)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s is granted by %d statements, want 1", action, len(found))
	}
	return found[0]
}

// TestAC1ScopedPolicyPlacesEachActionOnItsResource reads each action's statement: the simulation alone on the
// deployer's own role, the role rights on the baori- roles, the pass on them only to Lambda and the scheduler, the
// image rights on the one repository and every other action, tag:GetResources among them, on every resource.
func TestAC1ScopedPolicyPlacesEachActionOnItsResource(t *testing.T) {
	document := scoped(t)
	simulate := statementOf(t, document, "iam:SimulatePrincipalPolicy")
	if simulate.Resource != policyDeployer || len(simulate.Action) != 1 || simulate.Condition != nil {
		t.Fatalf("AC-1 the simulation statement is %+v", simulate)
	}
	roleRights := []string{"iam:TagRole", "iam:GetRole", "iam:ListRoleTags"}
	for _, action := range roleRights {
		if got := statementOf(t, document, action); got.Resource != baoriRoles || got.Condition != nil {
			t.Fatalf("AC-1 %s sits on %+v", action, got)
		}
	}
}

// TestAC1ScopedPolicyPassesBaoriRolesOnlyToLambdaAndTheScheduler reads the pass statement: on the baori- roles only,
// with the one condition naming exactly Lambda and the scheduler.
func TestAC1ScopedPolicyPassesBaoriRolesOnlyToLambdaAndTheScheduler(t *testing.T) {
	pass := statementOf(t, scoped(t), "iam:PassRole")
	services := pass.Condition["StringEquals"]["iam:PassedToService"]
	if pass.Resource != baoriRoles || len(pass.Action) != 1 || len(pass.Condition) != 1 ||
		!slices.Equal(services, []string{"lambda.amazonaws.com", "scheduler.amazonaws.com"}) {
		t.Fatalf("AC-1 the pass statement is %+v", pass)
	}
}

// TestAC1ScopedPolicyPutsImageRightsOnTheRepositoryAndTheRestOnEveryResource reads the image rights' statement and
// every other action's: only the IAM and ECR rights are narrowed, every other action sits on every resource.
func TestAC1ScopedPolicyPutsImageRightsOnTheRepositoryAndTheRestOnEveryResource(t *testing.T) {
	document := scoped(t)
	if document.Version != "2012-10-17" {
		t.Fatalf("the policy version is %q", document.Version)
	}
	image := []string{
		"ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer", "ecr:GetRepositoryPolicy", "ecr:SetRepositoryPolicy",
	}
	for _, action := range image {
		if got := statementOf(t, document, action); got.Resource != policyRepository || len(got.Action) != 4 {
			t.Fatalf("AC-1 %s sits on %+v", action, got)
		}
	}
	for _, action := range driver.Needed() {
		got := statementOf(t, document, action)
		if (action[:4] == "iam:" || action[:4] == "ecr:") == (got.Resource == "*") {
			t.Fatalf("AC-1 %s sits on %q", action, got.Resource)
		}
	}
	if statementOf(t, document, "tag:GetResources").Resource != "*" {
		t.Fatal("AC-1 tag:GetResources is not on every resource")
	}
}

// TestAC2ScopedPolicyGrantsEveryNeededActionOnceAndNoOther counts every granted action: each Needed() action exactly
// once, and iam:AttachRolePolicy beside the role writes on the boundary condition, nothing else, every statement named
// and every Deny only on the boundary; and a right no statement places is refused, not granted on *.
func TestAC2ScopedPolicyGrantsEveryNeededActionOnceAndNoOther(t *testing.T) {
	counts := map[string]int{}
	for _, statement := range scoped(t).Statement {
		if statement.Sid == "" || (statement.Effect != effectAllow && statement.Effect != effectDeny) {
			t.Fatalf("AC-2 the statement %+v is not a named Allow or Deny", statement)
		}
		if statement.Effect == effectDeny {
			continue
		}
		for _, action := range statement.Action {
			counts[action]++
		}
	}
	needed := append(driver.Needed(), "iam:AttachRolePolicy")
	if len(counts) != len(needed) {
		t.Fatalf("AC-2 the policy grants %d actions, Needed() has %d", len(counts), len(needed))
	}
	for _, action := range needed {
		if counts[action] != 1 {
			t.Fatalf("AC-2 %s is granted %d times", action, counts[action])
		}
	}
}

// TestAC2ScopedPolicyRefusesAnActionItCannotPlace hands the generator a right no narrow statement holds: it refuses,
// so a new IAM or ECR right in Needed() fails this build instead of being granted on every resource.
func TestAC2ScopedPolicyRefusesAnActionItCannotPlace(t *testing.T) {
	for _, unplaced := range []string{"iam:DeleteRole", "ecr:PutImage", "lambda", "s3:*", "*"} {
		t.Run(unplaced, func(t *testing.T) {
			text, err := driver.PlacedPolicy(append(driver.Needed(), unplaced), policyAccount, policyRepository,
				policyDeployer)
			if !errors.Is(err, driver.ErrPolicy) || text != "" {
				t.Fatalf("AC-2 %s placed: %q %v", unplaced, text, err)
			}
		})
	}
}

// TestAC3ScopedPolicyRefusesInputsOutsideTheAccount refuses every account, repository and deployer that is not the
// account's own, and a deployer role named baori- that could rewrite its own policy, and returns no policy, never a
// broader one.
func TestAC3ScopedPolicyRefusesInputsOutsideTheAccount(t *testing.T) {
	for _, tc := range []struct{ name, account, repository, deployer string }{
		{"short account", "12345678901", policyRepository, policyDeployer},
		{"empty account", "", policyRepository, policyDeployer},
		{"wildcard account", "*", policyRepository, policyDeployer},
		{"empty repository", policyAccount, "", policyDeployer},
		{"wildcard repository", policyAccount, "*", policyDeployer},
		{"repository wildcard name", policyAccount, "arn:aws:ecr:eu-west-3:123456789012:repository/*", policyDeployer},
		{
			"repository in another account", policyAccount, "arn:aws:ecr:eu-west-3:210987654321:repository/baori",
			policyDeployer,
		},
		{"not a repository", policyAccount, "arn:aws:s3:::baori-runtime", policyDeployer},
		{"empty deployer", policyAccount, policyRepository, ""},
		{"wildcard deployer", policyAccount, policyRepository, "arn:aws:iam::123456789012:role/*"},
		{"deployer in another account", policyAccount, policyRepository, "arn:aws:iam::210987654321:role/deployer"},
		{"deployer is a user", policyAccount, policyRepository, "arn:aws:iam::123456789012:user/deployer"},
		{"deployer named baori-", policyAccount, policyRepository, "arn:aws:iam::123456789012:role/baori-deployer"},
		{"deployer named baori- on a path", policyAccount, policyRepository, "arn:aws:iam::123456789012:role/ci/baori-x"},
		{"deployer path baori-", policyAccount, policyRepository, "arn:aws:iam::123456789012:role/baori-ci/deployer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, err := driver.ScopedPolicy(tc.account, tc.repository, tc.deployer)
			if !errors.Is(err, driver.ErrPolicy) || text != "" {
				t.Fatalf("AC-3 got %q %v, want a refusal", text, err)
			}
		})
	}
}
