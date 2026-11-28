package driver

import (
	"context"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
)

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
