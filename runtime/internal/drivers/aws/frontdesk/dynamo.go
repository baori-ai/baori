// Package frontdesk is the front desk on DynamoDB: one table per environment, an item per key under its scope and
// name, every write a conditional write so a retried call never doubles, and every read checked against the
// injected clock so an item is gone at its expiry whatever the table's own TTL sweep lag. It passes the one
// conformance suite in store/conformance/frontdesk unchanged.
package frontdesk

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// Service is the signing name and host of DynamoDB.
const Service = "dynamodb"

const (
	fieldTable     = "TableName"
	fieldKey       = "Key"
	fieldAttribute = "AttributeName"
	placeNow       = ":now"
	jsonVersion    = "1.0"
	targetOf       = "DynamoDB_20120810."
	conditional    = "ConditionalCheckFailedException"
	inUse          = "ResourceInUseException"
	notFound       = "ResourceNotFoundException"
	statusCreating = "CREATING"
	waitRounds     = 60
	waitStep       = time.Second
)

// The attributes an item keeps: the scope and name keys, the value, the count, the expiry in nanoseconds and the
// expiry in seconds the table's TTL sweep reads.
const (
	attrScope = "pk"
	attrName  = "sk"
	attrValue = "val"
	attrCount = "cnt"
	attrEnds  = "ends"
	// AttrTTL is the attribute the table's time to live reads.
	AttrTTL = "ttl_at"
)

// The condition expressions every write uses, so a retried write never doubles and a race has one winner.
const (
	absentOrExpired = "attribute_not_exists(#pk) OR #e <= :now"
	liveExpr        = "#e > :now"
	addCount        = "ADD #c :by"
	matchValue      = "#e > :now AND #e = :was AND #v = :value"
	matchNoValue    = "#e > :now AND #e = :was AND attribute_not_exists(#v)"
)

type attr map[string]string

type item map[string]attr

func str(text string) attr { return attr{"S": text} }

func num(n int64) attr { return attr{"N": strconv.FormatInt(n, 10)} }

func names() map[string]string {
	return map[string]string{"#pk": attrScope, "#e": attrEnds, "#v": attrValue, "#c": attrCount}
}

func nanos(at time.Time) int64 { return at.UnixNano() }

// ttlOf is the expiry in whole seconds, rounded up so the sweep never removes a live item.
func ttlOf(at time.Time) int64 {
	seconds := at.Unix()
	if at.Nanosecond() > 0 {
		seconds++
	}
	return seconds
}

func number(value attr) int64 {
	n, _ := strconv.ParseInt(value["N"], 10, 64)
	return n
}

// Client is the DynamoDB API the desk and the driver call.
type Client struct {
	Call *call.Client
}

func (c Client) do(ctx context.Context, operation string, in, out any) error {
	return c.Call.JSON(ctx, jsonVersion, targetOf+operation, in, out)
}

type tag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

func tagsOf(tags map[string]string) []tag {
	list := make([]tag, 0, len(tags))
	for key, value := range tags {
		list = append(list, tag{Key: key, Value: value})
	}
	return list
}

// CreateTable creates the desk's table with on-demand billing, the tags and the TTL sweep on its expiry attribute, and
// counts a table already there as created, so a retried attach makes one table.
func (c Client) CreateTable(ctx context.Context, table string, tags map[string]string) (string, error) {
	keys := []map[string]string{{fieldAttribute: attrScope, "KeyType": "HASH"}, {
		fieldAttribute: attrName,
		"KeyType":      "RANGE",
	}}
	defs := []map[string]string{{fieldAttribute: attrScope, "AttributeType": "S"}, {
		fieldAttribute:  attrName,
		"AttributeType": "S",
	}}
	err := c.do(ctx, "CreateTable", map[string]any{
		fieldTable: table, "KeySchema": keys, "AttributeDefinitions": defs, "BillingMode": "PAY_PER_REQUEST",
		"Tags": tagsOf(tags),
	}, nil)
	if err != nil && !call.Is(err, inUse) {
		return "", err
	}
	arn, err := c.active(ctx, table)
	if err != nil {
		return "", err
	}
	err = c.do(ctx, "UpdateTimeToLive", map[string]any{
		fieldTable: table, "TimeToLiveSpecification": map[string]any{"Enabled": true, fieldAttribute: AttrTTL},
	}, nil)
	if err != nil && !call.Is(err, "ValidationException") {
		return "", err
	}
	return arn, nil
}

// active waits, on the client's clock and a bounded number of rounds, until the table has left CREATING, and gives its
// ARN. DynamoDB refuses UpdateTimeToLive on a table still being created with ResourceNotFoundException.
func (c Client) active(ctx context.Context, table string) (string, error) {
	clock := c.Call.Clock
	if clock == nil {
		clock = scheduler.SystemClock{}
	}
	for range waitRounds {
		arn, status, err := c.describe(ctx, table)
		if err != nil || status != statusCreating {
			return arn, err
		}
		if err := clock.Sleep(ctx, waitStep); err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("the table %s was still being created after %d checks", table, waitRounds)
}

// ARN reads the table's ARN.
func (c Client) ARN(ctx context.Context, table string) (string, error) {
	arn, _, err := c.describe(ctx, table)
	return arn, err
}

// describe reads the table's ARN and status.
func (c Client) describe(ctx context.Context, table string) (arn, status string, err error) {
	var described struct {
		Table struct {
			TableArn    string `json:"TableArn"`
			TableStatus string `json:"TableStatus"`
		} `json:"Table"`
	}
	err = c.do(ctx, "DescribeTable", map[string]string{fieldTable: table}, &described)
	return described.Table.TableArn, described.Table.TableStatus, err
}

// TTL reads the attribute the table's time to live sweeps on, or empty when it is off.
func (c Client) TTL(ctx context.Context, table string) (string, error) {
	var described struct {
		Description struct {
			Status string `json:"TimeToLiveStatus"`
			Name   string `json:"AttributeName"`
		} `json:"TimeToLiveDescription"`
	}
	if err := c.do(ctx, "DescribeTimeToLive", map[string]string{fieldTable: table}, &described); err != nil {
		return "", err
	}
	if described.Description.Status != "ENABLED" && described.Description.Status != "ENABLING" {
		return "", nil
	}
	return described.Description.Name, nil
}
