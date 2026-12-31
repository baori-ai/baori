package driver

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/sqs"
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
	stringEquals  = "StringEquals"
)

// The rights and services an environment's role policy names that other policies of the driver name too.
const (
	getSecret        = "secretsmanager:GetSecretValue"
	createSecret     = "secretsmanager:CreateSecret"
	tagSecret        = "secretsmanager:TagResource"
	listSecrets      = "secretsmanager:ListSecrets"
	invokeFunction   = "lambda:InvokeFunction"
	createSchedule   = "scheduler:CreateSchedule"
	updateSchedule   = "scheduler:UpdateSchedule"
	deleteSchedule   = "scheduler:DeleteSchedule"
	lambdaService    = "lambda.amazonaws.com"
	schedulerService = "scheduler.amazonaws.com"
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
// only on the base image's repository, rds:ModifyDBCluster only on the clusters named baori-, and
// ecr:GetAuthorizationToken alone in its own statement on every resource, which AWS requires. It refuses an input
// outside the account and a deployer role named baori-, which the role rights would let rewrite its own policy.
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
		{Sid: "RunDatabaseSleep", Resource: "arn:aws:rds:*:" + account + ":cluster:" + rolesPrefix + "*"},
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
	case action == modifyCluster:
		return 7, nil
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

// scopedStatement is one statement of an environment's execution role policy: a list of resources and a condition.
type scopedStatement struct {
	Sid       string                         `json:"Sid"`
	Effect    string                         `json:"Effect"`
	Action    []string                       `json:"Action"`
	Resource  []string                       `json:"Resource"`
	Condition map[string]map[string][]string `json:"Condition,omitempty"`
}

// environmentPolicy is the inline policy of an environment's own execution role: every right names that environment's
// resources alone, its table, objects, secrets path, key folder, run database and the secret RDS keeps its password
// in, its queues, schedules, log group and its own function, so a staging role can never read production. Listing the
// secrets takes no resource, so it is granted on every one; it gives names and tags, never values. The RDS secret is
// named by RDS, so it is matched by the cluster ARN RDS tags it with.
// https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/rds-secrets-manager.html
func environmentPolicy(n names) (string, error) {
	scope := n.region + ":" + n.account
	statements := append(dataStatements(n, scope), workStatements(n, scope)...)
	for at := range statements {
		statements[at].Effect = allow
	}
	out, err := json.Marshal(map[string]any{"Version": policyVersion, "Statement": statements})
	return string(out), err
}

// dataStatements reach the environment's data: its front desk, objects, secrets path, key folder and run database.
func dataStatements(n names, scope string) []scopedStatement {
	cluster := rds.ClusterARN(n.region, n.account, n.cluster())
	secret := "arn:aws:secretsmanager:" + scope + ":secret:"
	return []scopedStatement{
		{Sid: "FrontDesk", Action: []string{
			"dynamodb:GetItem", "dynamodb:PutItem", "dynamodb:UpdateItem", "dynamodb:DeleteItem",
		}, Resource: []string{"arn:aws:dynamodb:" + scope + ":table/" + n.table()}},
		{Sid: "Objects", Action: []string{"s3:GetObject", "s3:PutObject"}, Resource: []string{
			"arn:aws:s3:::" + n.bucket() + "/*",
		}},
		{Sid: "Secrets", Action: []string{getSecret}, Resource: []string{secret + n.secrets() + "/*"}},
		{
			Sid: "KeyStore", Action: []string{createSecret, tagSecret, getSecret},
			Resource: []string{secret + n.keys() + "/*"},
		},
		{Sid: "KeyStoreList", Action: []string{listSecrets}, Resource: []string{everyResource}},
		{Sid: "RunDatabase", Action: []string{
			"rds-data:ExecuteStatement", "rds-data:BatchExecuteStatement", "rds-data:BeginTransaction",
			"rds-data:CommitTransaction", "rds-data:RollbackTransaction",
		}, Resource: []string{cluster}},
		{
			Sid: "RunDatabaseSecret", Action: []string{getSecret},
			Resource:  []string{secret + "rds!cluster-*"},
			Condition: map[string]map[string][]string{stringEquals: {rdsSecretTag: {cluster}}},
		},
	}
}

// workStatements reach the environment's work: its queues, schedules, log group and its own function.
func workStatements(n names, scope string) []scopedStatement {
	group := "arn:aws:logs:" + scope + ":log-group:" + logs.FunctionGroup(n.function())
	return []scopedStatement{
		{Sid: "Queues", Action: []string{
			"sqs:SendMessage", "sqs:ReceiveMessage", "sqs:DeleteMessage", "sqs:ChangeMessageVisibility",
			"sqs:GetQueueAttributes",
		}, Resource: []string{sqs.ARN(n.region, n.account, n.queue()), sqs.ARN(n.region, n.account, n.deadQueue())}},
		{Sid: "Schedules", Action: []string{
			createSchedule, updateSchedule, deleteSchedule,
		}, Resource: []string{"arn:aws:scheduler:" + scope + ":schedule/" + n.group() + "/*"}},
		{
			Sid: "PassSchedulerRole", Action: []string{passRole}, Resource: []string{n.roleARN(RoleScheduler)},
			Condition: map[string]map[string][]string{stringEquals: {passedService: {schedulerService}}},
		},
		{
			Sid: "Logs", Action: []string{"logs:CreateLogStream", "logs:PutLogEvents"},
			Resource: []string{group, group + ":*"},
		},
		{
			Sid: "SelfInvoke", Action: []string{invokeFunction},
			Resource: []string{n.functionARN(), n.functionARN() + ":*"},
		},
		{Sid: "OwnCapacity", Action: capacityRights(), Resource: []string{n.functionARN()}},
	}
}

// capacityRights are the two rights an emergency stop moves the cap of the function's own running copies with.
func capacityRights() []string {
	return []string{"lambda:PutFunctionConcurrency", "lambda:DeleteFunctionConcurrency"}
}

// rdsSecretTag is the tag RDS puts on the secret it keeps a cluster's master password in, naming the cluster.
const rdsSecretTag = "secretsmanager:ResourceTag/aws:rds:primaryDBClusterArn"
