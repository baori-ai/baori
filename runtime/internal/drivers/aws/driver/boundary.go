package driver

import (
	"encoding/json"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/sqs"
)

// BoundaryName is the managed policy the customer creates as the permissions boundary of every baori- role. The
// deployer holds no right on it, so it can never edit, detach or widen the boundary of the roles it makes.
const BoundaryName = "baori-boundary"

// The rights and the condition key that pin the boundary. IAM's service authorization reference lists the
// iam:PermissionsBoundary key on CreateRole, PutRolePolicy, AttachRolePolicy, PutRolePermissionsBoundary and
// DeleteRolePermissionsBoundary.
const (
	boundaryKey       = "iam:PermissionsBoundary"
	createRole        = "iam:CreateRole"
	putRolePolicy     = "iam:PutRolePolicy"
	putBoundary       = "iam:PutRolePermissionsBoundary"
	attachRolePolicy  = "iam:AttachRolePolicy"
	deleteBoundary    = "iam:DeleteRolePermissionsBoundary"
	deny              = "Deny"
	stringLike        = "StringLike"
	boundaryDocsPlace = "docs/drivers/aws.md, section Permissions boundary"
)

// ErrBoundary refuses a deploy whose grant lets the deployer write a baori- role's rights without the boundary.
var ErrBoundary = errors.New("the permissions boundary is missing from the deployer's grant")

// BoundaryARN is the ARN of the boundary policy in the account.
func BoundaryARN(account string) string { return "arn:aws:iam::" + account + ":policy/" + BoundaryName }

// boundedRights are the Needed() rights that write a role's permissions, granted only with the boundary named.
// iam:AttachRolePolicy is granted beside them on the same condition though the driver never calls it.
func boundedRights() []string { return []string{createRole, putRolePolicy, putBoundary} }

// boundaryDenials deny removing the boundary from a baori- role and every edit of the boundary policy itself, so no
// other statement the deployer holds can widen it.
func boundaryDenials(account string) []PolicyStatement {
	return []PolicyStatement{
		{
			Sid: "NoBoundaryRemoval", Effect: deny, Action: []string{deleteBoundary},
			Resource: "arn:aws:iam::" + account + ":role/" + rolesPrefix + "*",
		},
		{Sid: "NoBoundaryEdit", Effect: deny, Action: []string{
			"iam:CreatePolicyVersion", "iam:DeletePolicyVersion", "iam:SetDefaultPolicyVersion", "iam:DeletePolicy",
		}, Resource: BoundaryARN(account)},
	}
}

// boundaryStatement is one statement of the boundary policy, which also needs a list of resources and NotResource.
type boundaryStatement struct {
	Sid         string   `json:"Sid"`
	Effect      string   `json:"Effect"`
	Action      []string `json:"Action"`
	Resource    []string `json:"Resource,omitempty"`
	NotResource string   `json:"NotResource,omitempty"`
	// Condition narrows a statement the resource alone cannot, as the secret RDS names itself.
	Condition map[string]map[string][]string `json:"Condition,omitempty"`
}

// BoundaryPolicy is the policy the customer creates as baori-boundary: the most a baori- role may ever do, which is
// what the runtime, scheduler and environment roles hold in any region, and a deny on every IAM action outside the
// baori- roles. An environment role uses its baori- queues and reads the secret RDS keeps a baori- run database's
// password in, matched by the cluster ARN RDS tags that secret with, since RDS names the secret itself.
func BoundaryPolicy(account string) (string, error) {
	if !accountShape.MatchString(account) {
		return "", errors.Join(ErrPolicy, errors.New("the account is not 12 digits"))
	}
	scope := "*:" + account
	logs := "arn:aws:logs:" + scope + ":log-group:/aws/lambda/baori-*"
	secret := "arn:aws:secretsmanager:" + scope + ":secret:"
	statements := append(dataUse(scope, secret), []boundaryStatement{
		{Sid: "DataAPI", Action: []string{"rds-data:*"}, Resource: []string{everyResource}},
		{Sid: "Schedules", Action: []string{
			"scheduler:CreateSchedule", "scheduler:UpdateSchedule", "scheduler:DeleteSchedule",
		}, Resource: []string{"arn:aws:scheduler:" + scope + ":schedule/baori-*"}},
		{
			Sid: "PassSchedulerRole", Action: []string{passRole},
			Resource: []string{"arn:aws:iam::" + account + ":role/baori-" + RoleScheduler + "-*"},
		},
		{
			Sid: "Logs", Action: []string{"logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"},
			Resource: []string{logs, logs + ":*"},
		},
		{
			Sid: "InvokeFunctions", Action: []string{"lambda:InvokeFunction"},
			Resource: []string{"arn:aws:lambda:" + scope + ":function:baori-*"},
		},
		{
			Sid: "EmergencyStopCapacity", Action: capacityRights(),
			Resource: []string{"arn:aws:lambda:" + scope + ":function:baori-*"},
		},
	}...)
	statements = append(statements, environmentUse(account, scope)...)
	for at := range statements {
		statements[at].Effect = allow
	}
	statements = append(statements, boundaryStatement{
		Sid: "NoIAMOutsideBaoriRoles", Effect: deny, Action: []string{"iam:*"},
		NotResource: "arn:aws:iam::" + account + ":role/" + rolesPrefix + "*",
	})
	out, err := json.Marshal(map[string]any{"Version": policyVersion, "Statement": statements})
	return string(out), err
}

// dataUse is what the roles use of items, objects and secrets, with the key store Baori only adds keys to.
func dataUse(scope, secret string) []boundaryStatement {
	return []boundaryStatement{
		{Sid: "Items", Action: []string{
			"dynamodb:GetItem", "dynamodb:PutItem", "dynamodb:UpdateItem", "dynamodb:DeleteItem",
		}, Resource: []string{"arn:aws:dynamodb:" + scope + ":table/baori-*"}},
		{Sid: "Objects", Action: []string{"s3:GetObject", "s3:PutObject"}, Resource: []string{"arn:aws:s3:::baori-*/*"}},
		{Sid: "Secrets", Action: []string{getSecret}, Resource: []string{secret + "baori/*"}},
		{
			Sid: "KeyStore", Action: []string{"secretsmanager:CreateSecret", "secretsmanager:TagResource"},
			Resource: []string{secret + keyStorePrefix + "*"},
		},
		{Sid: "KeyStoreList", Action: []string{"secretsmanager:ListSecrets"}, Resource: []string{everyResource}},
	}
}

// environmentUse is what an environment role uses of what attach made: its baori- queues, and the secret RDS keeps a
// baori- run database's password in, matched by the cluster ARN RDS tags that secret with, as RDS names it itself.
func environmentUse(account, scope string) []boundaryStatement {
	return []boundaryStatement{
		{
			Sid: "RunDatabaseSecrets", Action: []string{getSecret},
			Resource: []string{"arn:aws:secretsmanager:" + scope + ":secret:rds!cluster-*"},
			Condition: map[string]map[string][]string{stringLike: {
				rdsSecretTag: {rds.ClusterARN("*", account, rolesPrefix+"*")},
			}},
		},
		{Sid: "Queues", Action: []string{
			"sqs:SendMessage", "sqs:ReceiveMessage", "sqs:DeleteMessage", "sqs:ChangeMessageVisibility",
			"sqs:GetQueueAttributes",
		}, Resource: []string{sqs.ARN("*", account, rolesPrefix+"*")}},
	}
}
