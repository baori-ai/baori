package lambda

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// SelfInvokeSid names the one statement of the self-invoke policy.
const SelfInvokeSid = "BaoriBranchSelfInvoke"

// EventRetries sets how many times Lambda retries an asynchronous invocation of one published version of the function
// that ended in an error. A parallel branch is sent to the exact version its parent runs, so the setting is written
// on that version: a crashed branch gets retries more tries and no more. Setting it again to the same value changes
// nothing.
func (c Client) EventRetries(ctx context.Context, name, version string, retries int) error {
	return c.rest(ctx, http.MethodPut, "/2019-09-25/functions/"+name+"/event-invoke-config",
		url.Values{"Qualifier": {version}}, map[string]int{"MaximumRetryAttempts": retries}, nil)
}

// SelfInvoke is the inline policy that lets a function start one more invocation of itself and nothing else: one
// statement allowing lambda:InvokeFunction on the function's own ARN and on its own qualified ARNs (functionARN:*),
// which are its versions and aliases. Both resources start with this function's full ARN and a colon or nothing, so
// the statement reaches no other function.
func SelfInvoke(functionARN string) string {
	document, _ := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{{
			"Sid": SelfInvokeSid, "Effect": "Allow", "Action": "lambda:InvokeFunction",
			"Resource": []string{functionARN, functionARN + ":*"},
		}},
	})
	return string(document)
}
