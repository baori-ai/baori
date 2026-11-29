package driver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/s3"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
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
		"scheduler:CreateScheduleGroup", "scheduler:DeleteScheduleGroup", "scheduler:CreateSchedule",
		"scheduler:UpdateSchedule", "scheduler:DeleteSchedule", "scheduler:TagResource", "tag:GetResources",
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
// BAORI_AWS_BASE_IMAGE names an ECR repository; every other plain right, ecr:GetAuthorizationToken among them, on "*".
func missingRights(ctx context.Context, identity lambda.IAM, probe boundaryProbe, region, repository string) (
	drivers.Access, error,
) {
	denied, err := deniedPlain(ctx, identity, probe.role, repository)
	if err != nil {
		return drivers.Access{}, err
	}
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

// deniedPlain simulates every right but the bounded role writes: the image and push rights on the repository when one
// is named, and the rest on every resource.
func deniedPlain(ctx context.Context, identity lambda.IAM, role, repository string) ([]string, error) {
	scoped := imageRights()
	if repository == "" {
		scoped = nil
	}
	plain := slices.DeleteFunc(Needed(), func(action string) bool {
		return slices.Contains(boundedRights(), action) || slices.Contains(scoped, action)
	})
	denied, err := identity.Denied(ctx, role, plain)
	if err != nil || len(scoped) == 0 {
		return denied, err
	}
	onRepository, err := identity.Denied(ctx, role, scoped, repository)
	return append(denied, onRepository...), err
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

// CreateLocation creates the location's two roles, the one the function runs as and the one the scheduler invokes
// it with, each tagged and bounded by the baori-boundary policy, and names the location by its account and region. It
// refuses a grant without the boundary condition before anything changes, and attaches the boundary to a role made
// before it.
func (d *Driver) CreateLocation(ctx context.Context, location drivers.Location) (drivers.LocationRef, error) {
	ref := drivers.LocationRef{ID: location.Account + ":" + location.Region}
	where, err := placeOf(ref)
	if err != nil {
		return drivers.LocationRef{}, err
	}
	tags := tagsOf(names{place: where, env: "location"}, drivers.Environment{Tags: location.Tags})
	delete(tags, TagEnvironment)
	identity := d.iam(where.region)
	if _, err := refuseUnbounded(ctx, identity, where.region); err != nil {
		return drivers.LocationRef{}, err
	}
	specs := []roleSpec{
		{name: where.role(RoleRuntime), service: "lambda.amazonaws.com", policy: runtimePolicy(where)},
		{name: where.role(RoleScheduler), service: "scheduler.amazonaws.com", policy: schedulerPolicy(where)},
	}
	boundary := BoundaryARN(where.account)
	if err := d.bound(ctx, identity.IAM, boundary, specs); err != nil {
		return drivers.LocationRef{}, err
	}
	for _, spec := range specs {
		if err := makeRole(ctx, identity.IAM, spec, boundary, tags); err != nil {
			return drivers.LocationRef{}, err
		}
	}
	return ref, nil
}

// AttachEnvironment creates the environment's object store with its lifecycle, its front desk table, its secrets path
// with a memory key, its function outside any VPC, its front door and WebSocket API and its schedule group, all
// tagged. Running it again makes nothing twice and never replaces the memory key. When a step fails it gives the
// environment's reference with the error and undoes nothing, since a re-run attach may be on a working environment:
// Remove on that reference stops whatever the attach made.
func (d *Driver) AttachEnvironment(
	ctx context.Context, location drivers.LocationRef, environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	ref := drivers.EnvironmentRef{Location: location, ID: EnvironmentID(location, environment)}
	n, err := namesOf(ref)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	located, err := d.iam(n.region).RoleTags(ctx, n.role(RoleRuntime))
	if err != nil {
		return ref, err
	}
	tags := tagsOf(n, environment)
	for key, value := range located {
		if _, set := tags[key]; !set {
			tags[key] = value
		}
	}
	compute := func(ctx context.Context, n names, tags map[string]string) error {
		return d.compute(ctx, n, tags, environment.Settings)
	}
	for _, step := range []func(context.Context, names, map[string]string) error{
		d.store, compute, d.doors, d.group,
	} {
		if err := step(ctx, n, tags); err != nil {
			return ref, err
		}
	}
	return ref, nil
}

func (d *Driver) store(ctx context.Context, n names, tags map[string]string) error {
	bucket := s3.Client{Call: d.client(n.region, s3.Service, s3.Service)}
	if err := bucket.CreateBucket(ctx, n.bucket(), tags, d.cfg.Lifecycle); err != nil {
		return err
	}
	desk := frontdesk.Client{Call: d.client(n.region, frontdesk.Service, frontdesk.Service)}
	if _, err := desk.CreateTable(ctx, n.table(), tags); err != nil {
		return err
	}
	key, err := d.cfg.MemoryKey()
	if err != nil {
		return err
	}
	vault := secrets.Client{Call: d.client(n.region, secrets.Service, secrets.Service)}
	_, err = vault.Create(ctx, secrets.MemoryKeyID(n.secrets()), key, tags)
	return err
}

// Settings are the environment variables the function reads its own resources from.
func Settings(n names) map[string]string {
	return map[string]string{
		"BAORI_FRONT_DESK_TABLE": n.table(), "BAORI_BUCKET": n.bucket(), "BAORI_SECRETS_PATH": n.secrets(),
		"BAORI_WAKES_GROUP": n.group(), "BAORI_WAKES_TARGET_ARN": n.liveARN(),
		"BAORI_WAKES_ROLE_ARN": n.roleARN(RoleScheduler), "BAORI_TARGET": "aws",
	}
}

// withSettings adds the environment's own settings to the driver's, never over one of the driver's.
func withSettings(n names, given map[string]string) map[string]string {
	out := Settings(n)
	for key, value := range given {
		if _, set := out[key]; !set {
			out[key] = value
		}
	}
	return out
}

// compute creates the function with its settings. A function already there keeps its settings: a later attach never
// changes one.
func (d *Driver) compute(ctx context.Context, n names, tags, given map[string]string) error {
	functions := lambda.Client{Call: d.client(n.region, lambda.Service, lambda.Service)}
	_, err := functions.Create(ctx, lambda.Spec{
		Name: n.function(), ImageURI: d.cfg.BaseImage, Role: n.roleARN(RoleRuntime), Env: withSettings(n, given),
		Tags: tags,
	})
	if err != nil {
		return err
	}
	return d.allowSelfInvoke(ctx, n)
}

func (d *Driver) doors(ctx context.Context, n names, tags map[string]string) error {
	gateway := apigw.Client{Call: d.client(n.region, apigw.Service, apigw.Service)}
	if _, err := gateway.FrontDoor(ctx, n.door(), n.liveARN(), tags); err != nil {
		return err
	}
	_, err := gateway.Socket(ctx, n.socket(), n.liveARN(), tags)
	return err
}

func (d *Driver) group(ctx context.Context, n names, tags map[string]string) error {
	list := make([]map[string]string, 0, len(tags))
	for key, value := range tags {
		list = append(list, map[string]string{"Key": key, "Value": value})
	}
	err := d.client(n.region, "scheduler", "scheduler").REST(ctx, http.MethodPost, "/schedule-groups/"+n.group(), nil,
		map[string]any{"ClientToken": secrets.Token(n.group()), "Tags": list}, nil)
	if call.Is(err, "ConflictException") {
		return nil
	}
	return err
}
