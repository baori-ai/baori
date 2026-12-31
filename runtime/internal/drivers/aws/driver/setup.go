package driver

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
)

// The two roles a location holds: the one the function runs as, and the one the scheduler invokes it with.
const (
	RoleRuntime   = "runtime"
	RoleScheduler = "scheduler"
)

// RootRights is the extra right the account's root user holds: every action, far beyond what the driver needs.
const RootRights = "*"

// Needed is every action the driver calls, the exact rights the customer's credentials need. A create that sends
// tags also needs its service's tag right (iam:TagRole for CreateRole). A role made before the permissions boundary
// gets it with iam:PutRolePermissionsBoundary. When it creates or updates a function from an image, Lambda checks the
// caller's ECR pull rights and, with the caller's repository policy rights, adds the statement that lets Lambda itself
// read the image. Pushing the agent image to that repository needs the registry token right and the five push rights.
func Needed() []string {
	return []string{
		"iam:CreateRole", "iam:TagRole", "iam:GetRole", "iam:ListRoleTags", "iam:PutRolePolicy", "iam:PassRole",
		"iam:PutRolePermissionsBoundary", "iam:SimulatePrincipalPolicy", "ecr:BatchGetImage",
		"ecr:GetDownloadUrlForLayer", "ecr:GetRepositoryPolicy", "ecr:SetRepositoryPolicy",
		"ecr:GetAuthorizationToken", "ecr:BatchCheckLayerAvailability", "ecr:InitiateLayerUpload",
		"ecr:UploadLayerPart", "ecr:CompleteLayerUpload", "ecr:PutImage",
		"lambda:CreateFunction", "lambda:GetFunction", "lambda:UpdateFunctionCode", "lambda:PublishVersion",
		"lambda:ListVersionsByFunction", "lambda:CreateAlias", "lambda:UpdateAlias", "lambda:GetAlias",
		"lambda:PutFunctionConcurrency", "lambda:DeleteFunctionConcurrency", "lambda:GetFunctionConcurrency",
		"lambda:PutProvisionedConcurrencyConfig", "lambda:DeleteProvisionedConcurrencyConfig",
		"lambda:UpdateFunctionConfiguration", "lambda:CreateFunctionUrlConfig", "lambda:GetFunctionUrlConfig",
		"lambda:UpdateFunctionUrlConfig", "lambda:AddPermission", "lambda:InvokeFunction", "lambda:DeleteFunction",
		"lambda:TagResource", "lambda:PutFunctionEventInvokeConfig",
		"apigateway:GET", "apigateway:POST", "apigateway:DELETE", "apigateway:TagResource",
		"s3:CreateBucket", "s3:PutBucketTagging",
		"s3:PutLifecycleConfiguration", "s3:GetLifecycleConfiguration", "dynamodb:CreateTable",
		"dynamodb:DescribeTable", "dynamodb:UpdateTimeToLive", "dynamodb:TagResource",
		"secretsmanager:CreateSecret", "secretsmanager:DescribeSecret", "secretsmanager:TagResource",
		"secretsmanager:DeleteSecret", "secretsmanager:RestoreSecret", "rds:CreateDBCluster", "rds:CreateDBInstance",
		"rds:DescribeDBClusters", modifyCluster,
		"rds:AddTagsToResource", "sqs:CreateQueue", "sqs:GetQueueUrl", "sqs:SetQueueAttributes", "sqs:TagQueue",
		"logs:CreateLogGroup", "logs:PutRetentionPolicy", "logs:TagResource", "scheduler:CreateScheduleGroup",
		"scheduler:DeleteScheduleGroup", "scheduler:CreateSchedule", "scheduler:UpdateSchedule",
		"scheduler:DeleteSchedule", "scheduler:TagResource", "tag:GetResources",
	}
}

func (d *Driver) iam(region string) lambda.IAM {
	identity := d.client(region, lambda.IAMService, lambda.IAMService)
	identity.Global = lambda.IAMGlobal
	return lambda.IAM{IAM: identity, STS: d.client(region, lambda.STSService, lambda.STSService)}
}

// roleOf turns the ARN a session signs in as into the ARN of its role, which the policy simulation reads.
func roleOf(principal string) string {
	head, rest, found := strings.Cut(principal, ":assumed-role/")
	if !found {
		return principal
	}
	name, _, _ := strings.Cut(rest, "/")
	return strings.Replace(head, ":sts:", ":iam:", 1) + ":role/" + name
}

// VerifyAccess proves the credentials work and lists every needed action they are not allowed. It refuses a grant that
// lets the deployer write a baori- role's rights without the boundary, and simulates the rights that write a role's
// permissions with the boundary named, as the driver always sends it.
func (d *Driver) VerifyAccess(ctx context.Context, credentials drivers.Credentials) (drivers.Access, error) {
	read, err := call.Source(credentials.Source, d.cfg.Env)
	if err != nil {
		return drivers.Access{}, err
	}
	checking := *d
	checking.credentials = read
	region := d.cfg.Env("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	identity := checking.iam(region)
	probe, err := refuseUnbounded(ctx, identity, region)
	if errors.Is(err, ErrBoundary) {
		return drivers.Access{}, err
	}
	if err != nil {
		return drivers.Access{}, fmt.Errorf("the credentials from %s do not sign in: %w", credentials.Source, err)
	}
	if probe.root {
		return drivers.Access{Missing: []string{}, Extra: []string{RootRights}}, nil
	}
	return missingRights(ctx, identity, probe, region, repositoryOf(d.cfg.BaseImage))
}

// missingRights lists the Needed() actions the caller is not allowed, in Needed() order. The image and push rights
// are simulated on the base image's repository, the one resource the scoped policy grants them on, when
// BAORI_AWS_BASE_IMAGE names an ECR repository; rds:ModifyDBCluster on a cluster named baori-; every other plain
// right, ecr:GetAuthorizationToken among them, on "*".
func missingRights(ctx context.Context, identity lambda.IAM, probe boundaryProbe, region, repository string) (
	drivers.Access, error,
) {
	denied, err := deniedPlain(ctx, identity, probe.role, repository)
	if err != nil {
		return drivers.Access{}, err
	}
	atRest, err := identity.Denied(ctx, probe.role, []string{modifyCluster},
		rds.ClusterARN(region, probe.account, rolesPrefix+"run-database"))
	if err != nil {
		return drivers.Access{}, err
	}
	denied = append(denied, atRest...)
	bounded, err := simulated(ctx, identity.IAM, probe.role, probe.resource(region), BoundaryARN(probe.account),
		boundedRights())
	if err != nil {
		return drivers.Access{}, err
	}
	missing := []string{}
	for _, action := range Needed() {
		if slices.Contains(denied, action) || (slices.Contains(boundedRights(), action) && !bounded[action]) {
			missing = append(missing, action)
		}
	}
	return drivers.Access{Missing: missing, Extra: []string{}}, nil
}

// deniedPlain simulates every right but the bounded role writes and the one on the run databases: the image and push
// rights on the repository when one is named, and the rest on every resource.
func deniedPlain(ctx context.Context, identity lambda.IAM, role, repository string) ([]string, error) {
	scoped := imageRights()
	if repository == "" {
		scoped = nil
	}
	plain := slices.DeleteFunc(Needed(), func(action string) bool {
		return slices.Contains(boundedRights(), action) || slices.Contains(scoped, action) || action == modifyCluster
	})
	denied, err := identity.Denied(ctx, role, plain)
	if err != nil || len(scoped) == 0 {
		return denied, err
	}
	onRepository, err := identity.Denied(ctx, role, scoped, repository)
	return append(denied, onRepository...), err
}

// keyStorePrefix starts the name of every secret the guard's key store keeps a key in (cryptojob/keystore/awssm). The
// guard may create such a secret and tag it, which is how a key is added, announced and retired; it is never granted
// PutSecretValue, UpdateSecret or DeleteSecret, so no key is replaced or removed (D173). ListSecrets takes no resource,
// so it is granted on every resource; it gives names and tags, never values. An environment's own role reaches only its
// folder under this prefix (names.keys). The location's runtime role reaches all of it: an older function still runs as
// that role, and keeps its keys right under the prefix.
const keyStorePrefix = "baori/keys/"

// RuntimePolicy is the inline policy of the role the function runs as in the account and region, so a test outside
// this package can read the key store's grant.
func RuntimePolicy(account, region string) string {
	return runtimePolicy(place{account: account, region: region})
}

// runtimePolicy is the inline policy of the role the function runs as. Its logs statement covers only the log
// groups Lambda writes the location's functions to, every one named baori-, and lets the function create its own.
func runtimePolicy(where place) string {
	scope := where.region + ":" + where.account
	logGroups := "arn:aws:logs:" + scope + ":log-group:/aws/lambda/baori-*"
	return `{"Version":"2012-10-17","Statement":[` +
		`{"Effect":"Allow","Action":["dynamodb:GetItem","dynamodb:PutItem","dynamodb:UpdateItem","dynamodb:DeleteItem"],` +
		`"Resource":"arn:aws:dynamodb:` + scope + `:table/baori-*"},` +
		`{"Effect":"Allow","Action":["s3:GetObject","s3:PutObject"],"Resource":"arn:aws:s3:::baori-*/*"},` +
		`{"Effect":"Allow","Action":"secretsmanager:GetSecretValue","Resource":"arn:aws:secretsmanager:` + scope +
		`:secret:baori/*"},{"Effect":"Allow","Action":["rds-data:*"],"Resource":"*"},` +
		`{"Effect":"Allow","Action":["secretsmanager:CreateSecret","secretsmanager:TagResource"],` +
		`"Resource":"arn:aws:secretsmanager:` + scope + `:secret:` + keyStorePrefix + `*"},` +
		`{"Effect":"Allow","Action":"secretsmanager:ListSecrets","Resource":"*"},` +
		`{"Effect":"Allow","Action":["scheduler:CreateSchedule","scheduler:UpdateSchedule","scheduler:DeleteSchedule"],` +
		`"Resource":"arn:aws:scheduler:` + scope + `:schedule/baori-*"},` +
		`{"Effect":"Allow","Action":"iam:PassRole","Resource":"` + where.roleARN(RoleScheduler) + `"},` +
		`{"Effect":"Allow","Action":["logs:CreateLogGroup","logs:CreateLogStream","logs:PutLogEvents"],` +
		`"Resource":["` + logGroups + `","` + logGroups + `:*"]}]}`
}

func schedulerPolicy(where place) string {
	return `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"lambda:InvokeFunction",` +
		`"Resource":"arn:aws:lambda:` + where.region + ":" + where.account + `:function:baori-*"}]}`
}

var _ drivers.OwnerChecker = (*Driver)(nil)

// CheckOwner reads whose the environment is, and writes nothing.
func (d *Driver) CheckOwner(ctx context.Context, location drivers.Location, environment drivers.Environment) error {
	_, _, err := d.settle(ctx, drivers.LocationRef{ID: location.Account + ":" + location.Region}, environment)
	return err
}

// FindEnvironment gives the environment without attaching it, and false when nothing of it is there. It writes nothing,
// and refuses one of another owner as CheckOwner does.
func (d *Driver) FindEnvironment(ctx context.Context, at drivers.Location, environment drivers.Environment) (
	drivers.EnvironmentRef, bool, error,
) {
	location := drivers.LocationRef{ID: at.Account + ":" + at.Region}
	settled, _, err := d.settle(ctx, location, environment)
	if err != nil {
		return drivers.EnvironmentRef{}, false, err
	}
	return drivers.EnvironmentRef{Location: location, ID: settled.ID}, len(settled.Held) > 0, nil
}

// settle checks the environment's owner on the tags of the location's resources and of the environment's own role,
// which the tagging API does not list.
func (d *Driver) settle(ctx context.Context, location drivers.LocationRef, environment drivers.Environment) (
	drivercommon.Settled, names, error,
) {
	idOf := func(one drivers.Environment) string { return EnvironmentID(location, one) }
	items, err := d.Inventory(ctx, location)
	if err != nil {
		return drivercommon.Settled{}, names{}, err
	}
	unnamed := environment
	unnamed.Application = ""
	ids := []string{environment.Attached}
	if environment.Attached == "" {
		ids = slices.Compact([]string{idOf(environment), idOf(unnamed)})
	}
	for _, id := range ids {
		roles, err := d.roleItems(ctx, drivers.EnvironmentRef{Location: location, ID: id})
		if err != nil {
			return drivercommon.Settled{}, names{}, err
		}
		items = append(items, roles...)
	}
	settled, err := drivercommon.Settle(items, environment, idOf)
	if err != nil {
		return drivercommon.Settled{}, names{}, err
	}
	n, err := namesOf(drivers.EnvironmentRef{Location: location, ID: settled.ID})
	return settled, n, err
}

// roleItems gives the role of an environment with its tags, or nothing when it has none.
func (d *Driver) roleItems(ctx context.Context, environment drivers.EnvironmentRef) ([]drivers.Item, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	tags, err := d.iam(n.region).RoleTags(ctx, n.environmentRole())
	if call.Is(err, noEntity) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tags[TagEnvironment] = n.env
	return []drivers.Item{{Kind: "iam:role", ID: n.environmentRoleARN(), Tags: tags}}, nil
}

// ownRole makes the environment's role, and puts the owner's tags on one already there when the person claimed it.
func (d *Driver) ownRole(settled drivercommon.Settled) func(context.Context, names, map[string]string) error {
	return func(ctx context.Context, n names, tags map[string]string) error {
		if err := d.makeEnvironmentRole(ctx, n, tags); err != nil || !settled.Claim {
			return err
		}
		return d.claim(ctx, n, settled.Environment)
	}
}

// claim puts the owner's tags on the environment's role, which carries them from then on.
func (d *Driver) claim(ctx context.Context, n names, environment drivers.Environment) error {
	values := url.Values{fieldAction: {"TagRole"}, fieldRole: {n.environmentRole()}}
	tagMembers(values, drivercommon.OwnerTags(environment))
	return iamQuery(ctx, d.iam(n.region).IAM, values, nil)
}

func tagMembers(values url.Values, tags map[string]string) {
	for at, key := range slices.Sorted(maps.Keys(tags)) {
		member := "Tags.member." + strconv.Itoa(at+1)
		values.Set(member+".Key", key)
		values.Set(member+".Value", tags[key])
	}
}
