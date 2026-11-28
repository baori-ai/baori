package driver

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ErrPolicy refuses a scoped policy the driver cannot build: an input that is not the account's own repository or
// role, or a needed action no statement places.
var ErrPolicy = errors.New("the scoped AWS policy is refused")

// The rights the scoped policy narrows: the role rights to the roles named baori-, the pass of those roles to the two
// services that use them, the policy simulation to the caller's own role and the image rights to the one repository.
const (
	simulate      = "iam:SimulatePrincipalPolicy"
	passRole      = "iam:PassRole"
	passedService = "iam:PassedToService"
	imagePrefix   = "ecr:"
	rolePrefix    = "iam:"
	everyResource = "*"
	policyVersion = "2012-10-17"
	allow         = "Allow"
)

var (
	repositoryShape = regexp.MustCompile(`^arn:aws:ecr:([a-z]{2}(?:-[a-z]+)+-[0-9]):([0-9]{12}):repository/` +
		`[a-z0-9][a-z0-9._/-]*$`)
	deployerShape = regexp.MustCompile(`^arn:aws:iam::([0-9]{12}):role/([A-Za-z0-9+=,.@_/-]+)$`)
	imageShape    = regexp.MustCompile(`^([0-9]{12})\.dkr\.ecr\.([a-z]{2}(?:-[a-z]+)+-[0-9])\.amazonaws\.com/` +
		`([a-z0-9][a-z0-9._/-]*?)(?::[A-Za-z0-9_][A-Za-z0-9_.-]*)?(?:@sha256:[0-9a-f]{64})?$`)
)

// repositoryOf gives the ARN of the ECR repository an image reference names (account.dkr.ecr.region.amazonaws.com/
// name, with or without a tag or digest), or empty when it names no ECR repository.
func repositoryOf(image string) string {
	found := imageShape.FindStringSubmatch(image)
	if found == nil {
		return ""
	}
	return "arn:aws:ecr:" + found[2] + ":" + found[1] + ":repository/" + found[3]
}

// rolesPrefix starts the name of every role the driver makes, the roles the scoped policy lets the deployer rewrite.
const rolesPrefix = "baori-"

// roleRights are the role actions the driver takes on the location's roles, every one named baori-, that change no
// role's rights: tagging and reading.
func roleRights() []string {
	return []string{"iam:TagRole", "iam:GetRole", "iam:ListRoleTags"}
}

// imageRights are the actions Lambda checks against the caller on the base image's repository.
func imageRights() []string {
	return []string{
		"ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer", "ecr:GetRepositoryPolicy", "ecr:SetRepositoryPolicy",
		"ecr:BatchCheckLayerAvailability", "ecr:InitiateLayerUpload", "ecr:UploadLayerPart", "ecr:CompleteLayerUpload",
		"ecr:PutImage",
	}
}

// registryToken is the one registry right AWS does not let a repository scope: the call names no repository, so it
// sits alone in its own statement on every resource.
const registryToken = "ecr:GetAuthorizationToken" //nolint:gosec // the name of an action, not a credential

// passedTo are the services a baori- role is ever passed to: Lambda runs the function as one, the scheduler invokes
// it with the other.
func passedTo() []string { return []string{"lambda.amazonaws.com", "scheduler.amazonaws.com"} }

// PolicyStatement is one statement of an IAM policy document.
type PolicyStatement struct {
	Sid       string                         `json:"Sid"`
	Effect    string                         `json:"Effect"`
	Action    []string                       `json:"Action"`
	Resource  string                         `json:"Resource"`
	Condition map[string]map[string][]string `json:"Condition,omitempty"`
}

// PolicyDocument is an IAM policy document.
type PolicyDocument struct {
	Version   string            `json:"Version"`
	Statement []PolicyStatement `json:"Statement"`
}

// ScopedPolicy is the policy the customer grants: every action of Needed() exactly once, the role rights only on the
// roles named baori-, the four rights that write a role's permissions only when the request names the baori-boundary
// policy as its permissions boundary, an explicit deny on removing that boundary or editing that policy, the role pass
// only to Lambda and the scheduler, the policy simulation only on the deployer's own role, the image and push rights
// only on the base image's repository, and ecr:GetAuthorizationToken alone in its own statement on every resource,
// which AWS requires. It refuses an input outside the account and a deployer role named baori-, which the role rights
// would let rewrite its own policy.
func ScopedPolicy(account, repositoryARN, deployerARN string) (string, error) {
	return scopedPolicy(Needed(), account, repositoryARN, deployerARN)
}

func scopedPolicy(actions []string, account, repositoryARN, deployerARN string) (string, error) {
	if err := checkScope(account, repositoryARN, deployerARN); err != nil {
		return "", err
	}
	roles := "arn:aws:iam::" + account + ":role/baori-*"
	statements := []PolicyStatement{
		{Sid: "SimulateOwnRole", Resource: deployerARN},
		{
			Sid: "BaoriRolesOnlyWithTheBoundary", Resource: roles, Action: []string{attachRolePolicy},
			Condition: map[string]map[string][]string{"StringEquals": {boundaryKey: {BoundaryARN(account)}}},
		},
		{Sid: "BaoriRoles", Resource: roles},
		{Sid: "PassBaoriRoles", Resource: roles, Condition: map[string]map[string][]string{
			"StringEquals": {passedService: passedTo()},
		}},
		{Sid: "BaseImageRepository", Resource: repositoryARN},
		{Sid: "Everything", Resource: everyResource},
		{Sid: "RegistryAuthorizationToken", Resource: everyResource},
	}
	for _, action := range actions {
		at, err := placed(action)
		if err != nil {
			return "", err
		}
		statements[at].Action = append(statements[at].Action, action)
	}
	document := PolicyDocument{Version: policyVersion}
	for _, statement := range statements {
		if len(statement.Action) > 0 {
			statement.Effect = allow
			document.Statement = append(document.Statement, statement)
		}
	}
	document.Statement = append(document.Statement, boundaryDenials(account)...)
	out, err := json.Marshal(document)
	return string(out), err
}

// placed gives the statement an action belongs in, and refuses an IAM or ECR action no narrow statement holds, so a
// new right in Needed() fails instead of being granted on every resource.
func placed(action string) (int, error) {
	switch {
	case action == simulate:
		return 0, nil
	case slices.Contains(boundedRights(), action):
		return 1, nil
	case slices.Contains(roleRights(), action):
		return 2, nil
	case action == passRole:
		return 3, nil
	case slices.Contains(imageRights(), action):
		return 4, nil
	case action == registryToken:
		return 6, nil
	case strings.HasPrefix(action, rolePrefix), strings.HasPrefix(action, imagePrefix),
		!strings.Contains(action, ":"), strings.Contains(action, everyResource):
		return 0, fmt.Errorf("%w: no statement places %q", ErrPolicy, action)
	default:
		return 5, nil
	}
}

func checkScope(account, repositoryARN, deployerARN string) error {
	if !accountShape.MatchString(account) {
		return fmt.Errorf("%w: the account %q is not 12 digits", ErrPolicy, account)
	}
	repository := repositoryShape.FindStringSubmatch(repositoryARN)
	if repository == nil || repository[2] != account {
		return fmt.Errorf("%w: %q is not an ECR repository ARN in account %s", ErrPolicy, repositoryARN, account)
	}
	deployer := deployerShape.FindStringSubmatch(deployerARN)
	if deployer == nil || deployer[1] != account {
		return fmt.Errorf("%w: %q is not an IAM role ARN in account %s", ErrPolicy, deployerARN, account)
	}
	path, name := deployer[2], deployer[2][strings.LastIndex(deployer[2], "/")+1:]
	if strings.HasPrefix(path, rolesPrefix) || strings.HasPrefix(name, rolesPrefix) {
		return fmt.Errorf("%w: the deployer %q is named %s*, so the policy would let it rewrite its own rights",
			ErrPolicy, deployerARN, rolesPrefix)
	}
	return nil
}
