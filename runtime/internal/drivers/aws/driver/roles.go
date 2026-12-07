package driver

import (
	"context"
	"encoding/xml"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
)

const (
	iamVersion  = "2010-05-08"
	fieldAction = "Action"
	fieldRole   = "RoleName"
	formType    = "application/x-www-form-urlencoded; charset=utf-8"
	noEntity    = "NoSuchEntity"
	entityThere = "EntityAlreadyExists"
	// notBoundary is a policy the probe names in place of the boundary: a grant that allows a role write with it
	// does not require the boundary.
	notBoundary = "baori-not-the-boundary"
)

// roleSpec is one role a location holds: its name, the service that assumes it and its inline policy.
type roleSpec struct{ name, service, policy string }

func iamQuery(ctx context.Context, client *call.Client, values url.Values, out any) error {
	values.Set("Version", iamVersion)
	header := http.Header{}
	header.Set("Content-Type", formType)
	answer, err := client.Do(ctx, call.Request{
		Method: http.MethodPost, Path: "/", Header: header, Body: []byte(values.Encode()),
	})
	if err != nil || out == nil {
		return err
	}
	if err := xml.Unmarshal(answer.Body, out); err != nil {
		return fmt.Errorf("the answer to %s is not the XML expected: %w", values.Get(fieldAction), err)
	}
	return nil
}

// simulated gives which actions the principal is allowed on the resource when the request names boundary as the
// role's permissions boundary.
func simulated(ctx context.Context, client *call.Client, principal, resource, boundary string,
	actions []string,
) (map[string]bool, error) {
	values := url.Values{
		fieldAction: {"SimulatePrincipalPolicy"}, "PolicySourceArn": {principal}, "ResourceArns.member.1": {resource},
		"ContextEntries.member.1.ContextKeyName": {boundaryKey}, "ContextEntries.member.1.ContextKeyType": {"string"},
		"ContextEntries.member.1.ContextKeyValues.member.1": {boundary},
	}
	for at, action := range actions {
		values.Set("ActionNames.member."+strconv.Itoa(at+1), action)
	}
	var answer struct {
		Results []struct {
			Action   string `xml:"EvalActionName"`
			Decision string `xml:"EvalDecision"`
		} `xml:"SimulatePrincipalPolicyResult>EvaluationResults>member"`
	}
	if err := iamQuery(ctx, client, values, &answer); err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, result := range answer.Results {
		allowed[result.Action] = result.Decision == "allowed"
	}
	return allowed, nil
}

// boundaryProbe is a caller's grant read for the boundary: its role, its account and whether it is the root user.
type boundaryProbe struct {
	role, account string
	root          bool
}

func (p boundaryProbe) resource(region string) string {
	return "arn:aws:iam::" + p.account + ":role/" + place{account: p.account, region: region}.role(RoleRuntime)
}

// everyRight are rights only a principal holding every right is allowed on every resource with no boundary named:
// the role writes and the user writes no scoped policy grants. An administrator (* or iam:* on *) is allowed them all.
func everyRight() []string {
	return append(boundedRights(), "iam:CreateUser", "iam:AttachUserPolicy")
}

// holdsEveryRight tells whether the principal is allowed every everyRight() action on every resource, as an
// administrator is, so it already holds whatever the boundary would limit.
func holdsEveryRight(ctx context.Context, identity lambda.IAM, principal string) (bool, error) {
	values := url.Values{fieldAction: {"SimulatePrincipalPolicy"}, "PolicySourceArn": {principal}}
	values.Set("ResourceArns.member.1", "*")
	for at, action := range everyRight() {
		values.Set("ActionNames.member."+strconv.Itoa(at+1), action)
	}
	var answer struct {
		Decisions []string `xml:"SimulatePrincipalPolicyResult>EvaluationResults>member>EvalDecision"`
	}
	if err := iamQuery(ctx, identity.IAM, values, &answer); err != nil {
		return false, err
	}
	allowed := len(answer.Decisions) == len(everyRight())
	for _, decision := range answer.Decisions {
		allowed = allowed && decision == "allowed"
	}
	return allowed, nil
}

// refuseUnbounded reads the caller and refuses, before anything changes, a grant that allows a role write naming a
// policy other than the boundary, as the scoped policy granted before the boundary does. The root user holds every
// right and is not probed; a principal allowed every right on every resource, as an administrator is, is accepted as
// it was before the boundary.
func refuseUnbounded(ctx context.Context, identity lambda.IAM, region string) (boundaryProbe, error) {
	principal, err := identity.Caller(ctx)
	if err != nil {
		return boundaryProbe{}, err
	}
	if strings.HasSuffix(principal, ":root") {
		return boundaryProbe{root: true}, nil
	}
	probe := boundaryProbe{role: roleOf(principal)}
	if parts := strings.Split(probe.role, ":"); len(parts) > 4 {
		probe.account = parts[4]
	}
	admin, err := holdsEveryRight(ctx, identity, probe.role)
	if err != nil || admin {
		return probe, err
	}
	other := "arn:aws:iam::" + probe.account + ":policy/" + notBoundary
	allowed, err := simulated(ctx, identity.IAM, probe.role, probe.resource(region), other, boundedRights())
	if err != nil {
		return boundaryProbe{}, err
	}
	for _, action := range boundedRights() {
		if allowed[action] {
			return boundaryProbe{}, boundaryRefusal(probe.account)
		}
	}
	return probe, nil
}

// boundaryRefusal is the one sentence a refused deploy prints: what is missing, who fixes it and the next step.
func boundaryRefusal(account string) error {
	return fmt.Errorf("%w, since its role rights on the %s* roles do not require the %s policy (%s), so the cloud "+
		"account owner must create that policy and grant the new scoped policy (see %s), then run deploy again",
		ErrBoundary, rolesPrefix, BoundaryName, BoundaryARN(account), boundaryDocsPlace)
}

// roleBoundary reads a role's permissions boundary, and whether the role is there at all.
func roleBoundary(ctx context.Context, client *call.Client, name string) (string, bool, error) {
	var got struct {
		Boundary string `xml:"GetRoleResult>Role>PermissionsBoundary>PermissionsBoundaryArn"`
	}
	err := iamQuery(ctx, client, url.Values{fieldAction: {"GetRole"}, fieldRole: {name}}, &got)
	if call.Is(err, noEntity) {
		return "", false, nil
	}
	return got.Boundary, err == nil, err
}

// bound attaches the boundary to every role already there without it, naming each in the log. It reads every role
// first, so when an attach fails the error names each role still without the boundary, and a rerun attaches only
// those.
func (d *Driver) bound(ctx context.Context, client *call.Client, boundary string, specs []roleSpec) error {
	unbounded := []string{}
	for _, spec := range specs {
		held, there, err := roleBoundary(ctx, client, spec.name)
		if err != nil {
			return err
		}
		if there && held != boundary {
			unbounded = append(unbounded, spec.name)
		}
	}
	for at, name := range unbounded {
		err := iamQuery(ctx, client, url.Values{
			fieldAction: {"PutRolePermissionsBoundary"}, fieldRole: {name}, "PermissionsBoundary": {boundary},
		}, nil)
		if err != nil {
			return fmt.Errorf("the permissions boundary %s is not yet on %s, run deploy again to attach it: %w",
				boundary, strings.Join(unbounded[at:], ", "), err)
		}
		d.cfg.Log.InfoContext(ctx, "permissions boundary attached", "role", name, "boundary", boundary)
	}
	return nil
}

// makeRole creates a role with the boundary, its tags and its trust, counting one already there as made, then writes
// its inline policy.
func makeRole(ctx context.Context, client *call.Client, spec roleSpec, boundary string,
	tags map[string]string,
) error {
	values := url.Values{
		fieldAction: {"CreateRole"}, fieldRole: {spec.name}, "AssumeRolePolicyDocument": {lambda.Trust(spec.service)},
		"PermissionsBoundary": {boundary},
	}
	keys := slices.Sorted(maps.Keys(tags))
	for at, key := range keys {
		member := "Tags.member." + strconv.Itoa(at+1)
		values.Set(member+".Key", key)
		values.Set(member+".Value", tags[key])
	}
	if err := iamQuery(ctx, client, values, nil); err != nil && !call.Is(err, entityThere) {
		return err
	}
	return iamQuery(ctx, client, url.Values{
		fieldAction: {"PutRolePolicy"}, fieldRole: {spec.name}, "PolicyName": {spec.name},
		"PolicyDocument": {spec.policy},
	}, nil)
}

// selfInvokeName is the inline policy, on the location's runtime role, that lets one environment's function start
// its own parallel branches as invocations of itself.
func (n names) selfInvokeName() string { return n.function() + "-self-invoke" }

// allowSelfInvoke writes the environment's self-invoke statement on the runtime role: lambda:InvokeFunction on the
// function's own ARN and its own versions (functionARN:*) only, as a branch wake is sent to the exact version its
// parent runs. Writing it again changes nothing.
func (d *Driver) allowSelfInvoke(ctx context.Context, n names) error {
	identity := d.iam(n.region)
	return iamQuery(ctx, identity.IAM, url.Values{
		fieldAction: {"PutRolePolicy"}, fieldRole: {n.role(RoleRuntime)}, "PolicyName": {n.selfInvokeName()},
		"PolicyDocument": {lambda.SelfInvoke(n.functionARN())},
	}, nil)
}

// branchRetries gives an asynchronous branch invocation of the version just published that crashed
// split.BranchRetries more tries, so a branch wake is delivered at most three times in all.
func branchRetries(ctx context.Context, functions lambda.Client, n names, version string) error {
	return functions.EventRetries(ctx, n.function(), version, split.BranchRetries)
}

// environmentRole is the role an environment's function runs as, named from the environment so the deployer's
// baori- role rights reach it, bounded by baori-boundary.
func (n names) environmentRole() string { return n.env + "-role" }

func (n names) environmentRoleARN() string {
	return "arn:aws:iam::" + n.account + ":role/" + n.environmentRole()
}

// makeEnvironmentRole creates the environment's own execution role with the boundary, its tags and its policy over the
// environment's own resources, attaching the boundary first to one made without it. A re-run makes no second role
// and writes the same policy.
func (d *Driver) makeEnvironmentRole(ctx context.Context, n names, tags map[string]string) error {
	policy, err := environmentPolicy(n)
	if err != nil {
		return err
	}
	identity := d.iam(n.region)
	boundary := BoundaryARN(n.account)
	spec := roleSpec{name: n.environmentRole(), service: lambdaService, policy: policy}
	if err := d.bound(ctx, identity.IAM, boundary, []roleSpec{spec}); err != nil {
		return err
	}
	return makeRole(ctx, identity.IAM, spec, boundary, tags)
}
