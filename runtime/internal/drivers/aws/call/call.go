// Package call is the one way every AWS client of the driver sends a request: the host comes from the endpoint seam,
// the request is signed with Signature Version 4 by the standard library alone, a test run refuses any host that is
// not local, and only throttling and server errors are retried, with capped exponential backoff and full jitter.
package call

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The environment keys the customer's credentials are read from, under the prefix the credentials source names.
const (
	KeyAccess = "AWS_ACCESS_KEY_ID"
	KeySecret = "AWS_SECRET_ACCESS_KEY" //nolint:gosec // the name of an environment key, not a credential
	KeyToken  = "AWS_SESSION_TOKEN"     //nolint:gosec // the name of an environment key, not a credential
)

const (
	headerToken     = "X-Amz-Security-Token" //nolint:gosec // the name of a header, not a credential
	headerTarget    = "X-Amz-Target"
	headerErrorType = "X-Amzn-Errortype"
	requestTimeout  = 30 * time.Second
	answerLimit     = 4 << 20
	// globalRegion is the region AWS accepts a request to a service's one global host signed for, such as IAM's.
	globalRegion = "us-east-1"
)

// Client sends signed requests to one AWS service.
type Client struct {
	// Settings is the endpoint seam and the region.
	Settings aws.Settings
	// Host is the service's host name in the regional address, such as lambda or dynamodb.
	Host string
	// Service is the Signature Version 4 signing name.
	Service string
	// Credentials reads the customer's credentials by key; it never holds a value itself.
	Credentials func(string) string
	// HTTP sends the requests; nil is a client with a thirty second timeout.
	HTTP *http.Client
	// Clock signs the requests and waits between attempts; nil is the system clock.
	Clock scheduler.Clock
	// Retry is the backoff; the zero value is the default.
	Retry Retry
	// Global is the address of a service that has one global host, such as IAM, used when the seam is empty. A request
	// to it is signed for us-east-1, the only region AWS accepts there, whatever Settings.Region says.
	Global string
}

// Request is one call: the method, the path, the query, the extra headers and the body.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   []byte
}

// Answer is a successful answer.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
}

// Base is the address the client reaches: the seam's endpoint, the service's global host, or the regional host.
func (c *Client) Base() string {
	if c.usesGlobal() {
		return c.Global
	}
	return c.Settings.EndpointFor(c.Host)
}

// usesGlobal says whether the client reaches its service's global host: Global is set and the seam is empty. The host
// and the signing region both come from it, so they never disagree.
func (c *Client) usesGlobal() bool {
	return c.Global != "" && c.Settings.Endpoint == ""
}

// signingRegion is the region a request is signed for: us-east-1 on a global host, else the client's own region.
func (c *Client) signingRegion() string {
	if c.usesGlobal() {
		return globalRegion
	}
	return c.Settings.Region
}

// Do sends the request, retrying throttling and server errors only, and gives a refusal as an *Error.
func (c *Client) Do(ctx context.Context, request Request) (Answer, error) {
	if err := c.Settings.Guard(); err != nil {
		return Answer{}, err
	}
	retry := c.Retry.filled()
	for attempt := 1; ; attempt++ {
		answer, err := c.once(ctx, request)
		if attempt >= retry.Attempts || !Retried(err) || ctx.Err() != nil {
			return answer, err
		}
		if slept := c.clock().Sleep(ctx, retry.Wait(attempt)); slept != nil {
			return answer, err
		}
	}
}

func (c *Client) clock() scheduler.Clock {
	if c.Clock == nil {
		return scheduler.SystemClock{}
	}
	return c.Clock
}

func (c *Client) once(ctx context.Context, request Request) (Answer, error) {
	built, err := c.build(ctx, request)
	if err != nil {
		return Answer{}, err
	}
	answer, err := drivercommon.HTTPClient(c.HTTP, requestTimeout).Do(built)
	if err != nil {
		return Answer{}, &Error{Action: action(request), Network: true, Service: c.Service, Region: c.signingRegion()}
	}
	defer func() { _ = answer.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
	if answer.StatusCode < http.StatusOK || answer.StatusCode >= http.StatusMultipleChoices {
		return Answer{}, &Error{
			Status: answer.StatusCode, Code: codeOf(answer.Header.Get(headerErrorType), body),
			Action: action(request), Service: c.Service, Region: c.signingRegion(),
		}
	}
	return Answer{Status: answer.StatusCode, Header: answer.Header, Body: body}, nil
}

func action(request Request) string {
	return request.Method + " " + request.Path + " " + request.Header.Get(headerTarget)
}

func (c *Client) build(ctx context.Context, request Request) (*http.Request, error) {
	base, err := url.Parse(c.Base())
	if err != nil {
		return nil, fmt.Errorf("the %s address cannot be read: %w", c.Service, err)
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + request.Path
	base.RawQuery = request.Query.Encode()
	built, err := http.NewRequestWithContext(ctx, request.Method, base.String(), bytes.NewReader(request.Body))
	if err != nil {
		return nil, fmt.Errorf("making the %s request: %w", c.Service, err)
	}
	for name, values := range request.Header {
		built.Header[name] = values
	}
	read := c.Credentials
	if read == nil {
		read = func(string) string { return "" }
	}
	if token := read(KeyToken); token != "" {
		built.Header.Set(headerToken, token)
	}
	_, err = sigv4.SignHTTP(built, sigv4.Scope{
		AccessKey: read(KeyAccess), Secret: read(KeySecret), Region: c.signingRegion(), Service: c.Service,
		Time: c.clock().Now(), NoChecksum: c.Service != "s3",
	})
	if err != nil {
		return nil, fmt.Errorf("signing the %s request: %w", c.Service, err)
	}
	return built, nil
}

// JSON sends a call of the AWS JSON protocol, the X-Amz-Target form DynamoDB and Secrets Manager speak, and reads the
// answer into out when out is not nil.
func (c *Client) JSON(ctx context.Context, version, target string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("writing the %s call %s: %w", c.Service, target, err)
	}
	header := http.Header{}
	header.Set("Content-Type", "application/x-amz-json-"+version)
	header.Set(headerTarget, target)
	answer, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/", Header: header, Body: body})
	if err != nil {
		return err
	}
	return read(answer.Body, out, target)
}

// REST sends a call of the REST JSON protocol, the form Lambda, API Gateway and the scheduler speak, with in as the
// body when it is not nil, and reads the answer into out when out is not nil.
func (c *Client) REST(ctx context.Context, method, path string, query url.Values, in, out any) error {
	var body []byte
	header := http.Header{}
	if in != nil {
		written, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("writing the %s call %s %s: %w", c.Service, method, path, err)
		}
		body = written
		header.Set("Content-Type", "application/json")
	}
	answer, err := c.Do(ctx, Request{Method: method, Path: path, Query: query, Header: header, Body: body})
	if err != nil {
		return err
	}
	return read(answer.Body, out, method+" "+path)
}

func read(body []byte, out any, what string) error {
	if out == nil || len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("the answer to %s is not the JSON expected: %w", what, err)
	}
	return nil
}
