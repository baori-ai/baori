package eventbridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ScheduledTime is the context attribute EventBridge Scheduler fills with a schedule's time in the target input.
const ScheduledTime = "<aws.scheduler.scheduled-time>"

// The retry policy every schedule carries, and the attempts and backoff of each request.
const (
	MaximumEventAge   = 3600
	MaximumRetries    = 5
	requestAttempts   = 3
	requestBackoff    = 200 * time.Millisecond
	requestCeiling    = 2 * time.Second
	soonest           = time.Minute
	atLayout          = "2006-01-02T15:04:05"
	headerToken       = "X-Amz-Security-Token" //nolint:gosec // the name of a header, not a credential
	headerErrorType   = "X-Amzn-Errortype"
	contentJSON       = "application/json"
	afterDelete       = "DELETE"
	afterNone         = "NONE"
	answerBodyLimit   = 1 << 16
	schedulesPath     = "/schedules/"
	groupNameQuery    = "groupName"
	clientTokenQuery  = "clientToken"
	tokenBytes        = 16
	stateEnabled      = "ENABLED"
	windowOff         = "OFF"
	zoneUTC           = "UTC"
	statusConflict    = http.StatusConflict
	statusNotFound    = http.StatusNotFound
	statusTooManyCall = http.StatusTooManyRequests
)

type retryPolicy struct {
	MaximumEventAgeInSeconds int `json:"MaximumEventAgeInSeconds"`
	MaximumRetryAttempts     int `json:"MaximumRetryAttempts"`
}

type target struct {
	Arn         string      `json:"Arn"`
	RoleArn     string      `json:"RoleArn"`
	Input       string      `json:"Input"`
	RetryPolicy retryPolicy `json:"RetryPolicy"`
}

type window struct {
	Mode string `json:"Mode"`
}

// schedule is every field a create or an update sends, since an update resets a field it leaves out.
type schedule struct {
	ClientToken                string `json:"ClientToken"`
	GroupName                  string `json:"GroupName"`
	ScheduleExpression         string `json:"ScheduleExpression"`
	ScheduleExpressionTimezone string `json:"ScheduleExpressionTimezone"`
	FlexibleTimeWindow         window `json:"FlexibleTimeWindow"`
	ActionAfterCompletion      string `json:"ActionAfterCompletion"`
	State                      string `json:"State"`
	Target                     target `json:"Target"`
}

// Once arms a one-time wake as an at() schedule in UTC that deletes itself. A time under a minute ahead is armed a
// minute from now, so the driver never relies on a time already past.
func (c *Client) Once(ctx context.Context, wake wakes.Wake) error {
	at, now := wake.At.UTC(), c.settings.Clock.Now().UTC()
	if at.Before(now.Add(soonest)) {
		at = now.Add(soonest)
	}
	return c.arm(ctx, wake, "at("+at.Format(atLayout)+")", zoneUTC, afterDelete)
}

// Repeat arms a repeating wake as a cron() schedule in the route's zone.
func (c *Client) Repeat(ctx context.Context, wake wakes.Wake, cadence entries.Schedule) error {
	expression, zone, err := Expression(cadence)
	if err != nil {
		return err
	}
	return c.arm(ctx, wake, expression, zone, afterNone)
}

// Cancel deletes a wake's schedule; one already gone counts as cancelled.
func (c *Client) Cancel(ctx context.Context, wake wakes.Wake) error {
	status, code, err := c.send(ctx, http.MethodDelete, wake.Name, nil)
	if err != nil || status == statusNotFound || ok(status) {
		return err
	}
	return &wakes.Refusal{Status: status, Code: code, Action: "DELETE " + schedulesPath + wake.Name}
}

func (c *Client) arm(ctx context.Context, wake wakes.Wake, expression, zone, after string) error {
	input := Input(wakes.Payload{Kind: wake.Kind, Name: wake.Name, At: ScheduledTime, Step: wake.Step})
	body := &schedule{
		GroupName: c.settings.Group, ScheduleExpression: expression, ScheduleExpressionTimezone: zone,
		FlexibleTimeWindow: window{Mode: windowOff}, ActionAfterCompletion: after, State: stateEnabled,
		Target: target{
			Arn: c.settings.TargetARN, RoleArn: c.settings.RoleARN, Input: input,
			RetryPolicy: retryPolicy{MaximumEventAgeInSeconds: MaximumEventAge, MaximumRetryAttempts: MaximumRetries},
		},
	}
	method := http.MethodPost
	status, code, err := c.send(ctx, method, wake.Name, body)
	if err == nil && status == statusConflict {
		method = http.MethodPut
		status, code, err = c.send(ctx, method, wake.Name, body)
	}
	if err != nil || ok(status) {
		return err
	}
	return &wakes.Refusal{Status: status, Code: code, Action: method + " " + schedulesPath + wake.Name}
}

// Input is the target input of a wake, with the context attribute written as it is, never escaped, since the
// scheduler fills only the literal <aws.scheduler.scheduled-time>.
func Input(payload wakes.Payload) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(payload)
	return strings.TrimSpace(out.String())
}

func ok(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

func retried(status int) bool {
	return status == statusTooManyCall || status >= http.StatusInternalServerError
}

// send makes a request in up to three attempts, retrying a throttle, a server error or the network with a backoff.
// Each call carries a fresh client token, which the scheduler requires, and its retries carry the same one, so a
// retried request is applied once while a later call with the same body is applied again.
func (c *Client) send(ctx context.Context, method, name string, in *schedule) (int, string, error) {
	token, err := clientToken()
	if err != nil {
		return 0, "", err
	}
	var body []byte
	if in != nil {
		in.ClientToken = token
		body, _ = json.Marshal(in) //nolint:gosec // ClientToken is an idempotency token, not a credential
	}
	wait := requestBackoff
	for attempt := 1; ; attempt++ {
		status, code, err := c.sendOnce(ctx, method, name, token, body)
		if (err == nil && !retried(status)) || attempt == requestAttempts || ctx.Err() != nil {
			return status, code, err
		}
		if slept := c.settings.Clock.Sleep(ctx, wait); slept != nil {
			return status, code, err
		}
		wait = min(2*wait, requestCeiling)
	}
}

func (c *Client) sendOnce(ctx context.Context, method, name, token string, body []byte) (int, string, error) {
	request, err := c.request(ctx, method, name, token, body)
	if err != nil {
		return 0, "", err
	}
	answer, err := c.settings.Client.Do(request)
	if err != nil {
		return 0, "", fmt.Errorf("%s %s%s did not reach the scheduler at %s: %w", method, schedulesPath, name,
			c.base.Host, err)
	}
	defer func() { _ = answer.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(answer.Body, answerBodyLimit))
	return answer.StatusCode, codeOf(answer.Header.Get(headerErrorType), data), nil
}

func (c *Client) request(ctx context.Context, method, name, token string, body []byte) (*http.Request, error) {
	address := *c.base
	address.Path = strings.TrimSuffix(address.Path, "/") + schedulesPath + name
	if method == http.MethodDelete {
		address.RawQuery = clientTokenQuery + "=" + token + "&" + groupNameQuery + "=" + sigv4.Encode(c.settings.Group)
	}
	request, err := http.NewRequestWithContext(ctx, method, address.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("making the request %s %s%s: %w", method, schedulesPath, name, err)
	}
	if body != nil {
		request.Header.Set("Content-Type", contentJSON)
	}
	env := c.settings.Env
	if token := env(KeyToken); token != "" {
		request.Header.Set(headerToken, token)
	}
	_, err = sigv4.SignHTTP(request, sigv4.Scope{
		AccessKey: env(KeyAccess), Secret: env(KeySecret), Region: c.settings.Region, Service: Service,
		Time: c.settings.Clock.Now(), NoChecksum: true,
	})
	if err != nil {
		return nil, fmt.Errorf("signing the request %s %s%s: %w", method, schedulesPath, name, err)
	}
	return request, nil
}

// codeOf is the error code an answer names, from its error type header or the __type of its body.
func codeOf(header string, body []byte) string {
	if header != "" {
		code, _, _ := strings.Cut(header, ":")
		return code
	}
	var answer struct {
		Type string `json:"__type"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return ""
	}
	return answer.Type[strings.LastIndex(answer.Type, "#")+1:]
}

// clientToken is a fresh random token for one create, update or delete.
func clientToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("making a client token: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
