// Package logs makes an environment's CloudWatch log groups before any function first runs, each with its retention
// set, so no log is kept forever. A log group CreateLogGroup makes has no retention and never expires until
// PutRetentionPolicy sets one, so the gate always sets it, on a new group and on one already there. It speaks the AWS
// JSON 1.1 protocol (X-Amz-Target Logs_20140328.*), signed through aws/call, with no SDK.
// https://docs.aws.amazon.com/AmazonCloudWatchLogs/latest/APIReference/API_CreateLogGroup.html
// https://docs.aws.amazon.com/AmazonCloudWatchLogs/latest/APIReference/API_PutRetentionPolicy.html
package logs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Service is the signing name and host of CloudWatch Logs.
const Service = "logs"

const (
	jsonVersion = "1.1"
	targetOf    = "Logs_20140328."
	exists      = "ResourceAlreadyExistsException"
)

// The retention an environment with no setting gets: a week in staging, a month in production.
const (
	StagingDays    = 7
	ProductionDays = 30
)

// ErrRetention refuses a retention CloudWatch Logs does not accept.
var ErrRetention = errors.New("the log retention is not one CloudWatch Logs accepts")

// Allowed is every retention in days PutRetentionPolicy accepts, in order.
func Allowed() []int {
	return []int{
		1, 3, 5, 7, 14, 30, 60, 90, 120, 150, 180, 365, 400, 545, 731, 1096, 1827, 2192, 2557, 2922, 3288, 3653,
	}
}

// Retention is the retention of an environment's log groups: the set value when it is one of Allowed(), else 30 days
// in production and 7 days in staging. An empty setting takes the default; any other value is refused.
func Retention(setting string, production bool) (int, error) {
	setting = strings.TrimSpace(setting)
	if setting == "" {
		if production {
			return ProductionDays, nil
		}
		return StagingDays, nil
	}
	days, err := strconv.Atoi(setting)
	if err != nil || !slices.Contains(Allowed(), days) {
		return 0, fmt.Errorf("%w: %q days, use one of %v", ErrRetention, setting, Allowed())
	}
	return days, nil
}

// FunctionGroup is the log group Lambda writes a function's logs to.
func FunctionGroup(function string) string { return "/aws/lambda/" + function }

// Client is the CloudWatch Logs API.
type Client struct {
	Call *call.Client
}

func (c Client) do(ctx context.Context, operation string, in any) error {
	return c.Call.JSON(ctx, jsonVersion, targetOf+operation, in, nil)
}

// Ensure makes the log group with its tags, counting one already there as made, then sets its retention, so a re-run
// makes nothing twice and leaves the retention it was given.
func (c Client) Ensure(ctx context.Context, group string, days int, tags map[string]string) error {
	if !slices.Contains(Allowed(), days) {
		return fmt.Errorf("%w: %d days for %s", ErrRetention, days, group)
	}
	in := map[string]any{"logGroupName": group}
	if len(tags) > 0 {
		in["tags"] = tags
	}
	if err := c.do(ctx, "CreateLogGroup", in); err != nil && !call.Is(err, exists) {
		return err
	}
	return c.do(ctx, "PutRetentionPolicy", map[string]any{"logGroupName": group, "retentionInDays": days})
}
