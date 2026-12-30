package lambdart

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/proxied"
)

// event is one invocation's event as far as the bootstrap reads it: a function URL or API Gateway HTTP front door
// request in Lambda's payload format 2.0. Only the fields the proxy and the classifier read are kept.
type event struct {
	Version  string            `json:"version"`
	RawPath  string            `json:"rawPath"`
	RawQuery string            `json:"rawQueryString"`
	Cookies  []string          `json:"cookies"`
	Headers  map[string]string `json:"headers"`
	Body     string            `json:"body"`
	Base64   bool              `json:"isBase64Encoded"`
	Context  requestContext    `json:"requestContext"`
}

type requestContext struct {
	DomainName string      `json:"domainName"`
	HTTP       httpContext `json:"http"`
	Authorizer *authorizer `json:"authorizer"`
	// EventType and ConnectionID are set only on an API Gateway WebSocket route event, which has no version.
	EventType    string   `json:"eventType"`
	ConnectionID string   `json:"connectionId"`
	RouteKey     string   `json:"routeKey"`
	Identity     identity `json:"identity"`
}

// identity is where a WebSocket route event names the caller's address.
type identity struct {
	SourceIP string `json:"sourceIp"`
}

type httpContext struct {
	Method   string `json:"method"`
	SourceIP string `json:"sourceIp"`
}

type authorizer struct {
	IAM *struct {
		AccountID string `json:"accountId"`
	} `json:"iam"`
}

// functionAddress says whether the event is a request to the function address signed with IAM: payload 2.0 from a
// lambda-url domain with a method and an IAM caller. The API Gateway HTTP front door also sends payload 2.0, from its
// own domain, so the version alone is not enough.
func (e event) functionAddress() bool {
	return e.Version == "2.0" && strings.Contains(e.Context.DomainName, ".lambda-url.") &&
		e.Context.HTTP.Method != "" && e.Context.Authorizer != nil && e.Context.Authorizer.IAM != nil
}

// frontDoor says whether the event is a request through the API Gateway HTTP front door: payload 2.0 from an
// execute-api domain with a method. It is told apart from a function address request by its requestContext (the
// domain), never by the version, which both send, and from a WebSocket route event, which carries an event type.
func (e event) frontDoor() bool {
	return e.Version == "2.0" && strings.Contains(e.Context.DomainName, ".execute-api.") &&
		e.Context.HTTP.Method != "" && e.Context.EventType == ""
}

// socket says whether the event is an API Gateway WebSocket route event: no version, an execute-api domain, an event
// type, a route key and a connection id.
func (e event) socket() bool {
	return e.Version == "" && strings.Contains(e.Context.DomainName, ".execute-api.") && e.Context.EventType != "" &&
		e.Context.RouteKey != "" && e.Context.ConnectionID != ""
}

// forwarded says whether the proxy forwards a header. It never forwards the hop-by-hop headers, which belong to the
// caller's own connection, the Host, which is the guard's loopback address, or the AWS signing headers, which Lambda
// has already checked and the guard has no use for.
func forwarded(name string) bool {
	switch name {
	case "Connection", "Keep-Alive", "Transfer-Encoding", "Upgrade", "Te", "Trailer", "Host", "Content-Length",
		"Authorization", "X-Amz-Date", "X-Amz-Security-Token", "X-Amz-Content-Sha256", proxied.KeyHeader, proxied.HostHeader:
		return false
	}
	return !strings.HasPrefix(name, "Proxy-")
}

// request builds the guard request the event names, refusing a path that does not start with "/", which could
// otherwise name another host: its method, raw path and query and body, its headers less the
// dropped ones, the guard key the caller sent in proxied.KeyHeader as Authorization, its cookies, and the caller's own
// address and the domain it called in proxied.Header and proxied.HostHeader, in place of any the caller sent.
func (e event) request(ctx context.Context, guard string) (*http.Request, error) {
	body := e.Body
	if e.Base64 {
		decoded, err := base64.StdEncoding.DecodeString(e.Body)
		if err != nil {
			return nil, fmt.Errorf("the function address request body is not base64: %w", err)
		}
		body = string(decoded)
	}
	if !strings.HasPrefix(e.RawPath, "/") {
		return nil, fmt.Errorf("the function address request path %q does not start with /", e.RawPath)
	}
	target := guard + e.RawPath
	if e.RawQuery != "" {
		target += "?" + e.RawQuery
	}
	req, err := http.NewRequestWithContext(ctx, e.Context.HTTP.Method, target, strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("the function address request cannot be sent to the guard: %w", err)
	}
	for name, value := range e.Headers {
		if canonical := http.CanonicalHeaderKey(name); forwarded(canonical) {
			req.Header.Set(canonical, value)
		}
	}
	for name, value := range map[string]string{
		"Authorization": e.header(proxied.KeyHeader), "Cookie": strings.Join(e.Cookies, "; "),
		proxied.HostHeader: e.Context.DomainName,
	} {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	req.Header.Set(proxied.Header, e.Context.HTTP.SourceIP)
	return req, nil
}

// header gives the value of one of the event's headers, whatever case the caller wrote its name in.
func (e event) header(name string) string {
	for written, value := range e.Headers {
		if http.CanonicalHeaderKey(written) == name {
			return value
		}
	}
	return ""
}
