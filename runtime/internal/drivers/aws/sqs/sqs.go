// Package sqs makes an environment's one standard SQS queue and its one dead-letter queue (B29), both encrypted with
// SSE-SQS, the queue sending a message to the dead-letter queue after a bounded number of receives. It speaks the AWS
// JSON 1.0 protocol (X-Amz-Target AmazonSQS.*), signed through aws/call, with no SDK. CreateQueue with the same name
// and attributes answers the queue already there, so a re-run makes nothing twice; a queue there with other
// attributes is brought to these with SetQueueAttributes.
// https://docs.aws.amazon.com/AWSSimpleQueueService/latest/APIReference/API_CreateQueue.html
// https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/sqs-dead-letter-queues.html
package sqs

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Service is the signing name and host of SQS.
const Service = "sqs"

const (
	jsonVersion = "1.0"
	targetOf    = "AmazonSQS."
	// MaxReceives is how many times a message is received before it moves to the dead-letter queue.
	MaxReceives = 5
	// deadRetention keeps a dead letter the longest SQS allows, 14 days, so a person can read it.
	deadRetention = 14 * 24 * 60 * 60
)

// The codes SQS answers a CreateQueue whose name is taken with other attributes, under the JSON and the query names.
func taken() []string { return []string{"QueueNameExists", "QueueAlreadyExists"} }

// Queues are an environment's queue and dead-letter queue, by name, in one account and region.
type Queues struct {
	Region, Account string
	Queue, Dead     string
	Tags            map[string]string
}

// ARN is the ARN of a queue, which SQS builds from the region, account and name.
func ARN(region, account, name string) string {
	return "arn:aws:sqs:" + region + ":" + account + ":" + name
}

// Client is the SQS API.
type Client struct {
	Call *call.Client
}

func (c Client) do(ctx context.Context, operation string, in, out any) error {
	return c.Call.JSON(ctx, jsonVersion, targetOf+operation, in, out)
}

// Attributes are the dead-letter queue's and the queue's attributes: both SSE-SQS, the dead-letter queue keeping a
// message 14 days and the queue moving one there after MaxReceives receives.
func Attributes(q Queues) (dead, queue map[string]string, err error) {
	redrive, err := json.Marshal(map[string]string{
		"deadLetterTargetArn": ARN(q.Region, q.Account, q.Dead), "maxReceiveCount": strconv.Itoa(MaxReceives),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("writing the redrive policy of %s: %w", q.Queue, err)
	}
	dead = map[string]string{"SqsManagedSseEnabled": "true", "MessageRetentionPeriod": strconv.Itoa(deadRetention)}
	queue = map[string]string{"SqsManagedSseEnabled": "true", "RedrivePolicy": string(redrive)}
	return dead, queue, nil
}

// Ensure makes the dead-letter queue first, then the queue that sends to it, each tagged; a queue already there is
// kept and set to these attributes.
func (c Client) Ensure(ctx context.Context, q Queues) error {
	dead, queue, err := Attributes(q)
	if err != nil {
		return err
	}
	if err := c.one(ctx, q.Dead, dead, q.Tags); err != nil {
		return err
	}
	return c.one(ctx, q.Queue, queue, q.Tags)
}

func (c Client) one(ctx context.Context, name string, attributes, tags map[string]string) error {
	in := map[string]any{"QueueName": name, "Attributes": attributes}
	if len(tags) > 0 {
		in["tags"] = tags
	}
	err := c.do(ctx, "CreateQueue", in, nil)
	if err == nil || !call.Is(err, taken()...) {
		return err
	}
	var found struct {
		URL string `json:"QueueUrl"`
	}
	if err := c.do(ctx, "GetQueueUrl", map[string]string{"QueueName": name}, &found); err != nil {
		return err
	}
	return c.do(ctx, "SetQueueAttributes", map[string]any{"QueueUrl": found.URL, "Attributes": attributes}, nil)
}
