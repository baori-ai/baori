package lambdart

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

// MaxBuffered is the most a buffered answer to API Gateway may hold: Lambda refuses a synchronous response payload
// over 6 MB, so a larger guard answer is reported as an error rather than cut short.
const MaxBuffered = 6 << 20

// doorAnswer is an API Gateway HTTP API answer in payload format 2.0.
type doorAnswer struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Cookies    []string          `json:"cookies"`
	Body       string            `json:"body"`
	Base64     bool              `json:"isBase64Encoded"`
}

// The fixed answers the front door gives when the guard cannot answer: no internal detail ever reaches the caller.
func doorBadRequest() doorAnswer {
	return fixedDoor(http.StatusBadRequest, `{"error":"The request could not be passed to the guard."}`)
}

func doorBadGateway() doorAnswer {
	return fixedDoor(http.StatusBadGateway, `{"error":"The runtime could not reach its guard."}`)
}

func fixedDoor(status int, body string) doorAnswer {
	header := map[string]string{"Content-Type": jsonType}
	return doorAnswer{StatusCode: status, Headers: header, Cookies: []string{}, Body: body}
}

// frontDoor sends a front door request to the guard on the loopback, under the same header, key and caller-address
// rules as a function address request (event.request), except that the caller's own Authorization is passed on
// (callerKey), and answers the guard's status, headers, cookies and body
// buffered. A guard that cannot be reached or does not answer in time gives 502; an answer larger than Lambda takes
// buffered is an invocation error.
func (l Loop) frontDoor(ctx context.Context, next invoked) error {
	bounded, cancel := l.bounded(ctx, next)
	defer cancel()
	req, err := next.event.request(bounded, l.Guard)
	if err != nil {
		return l.door(ctx, next.id, doorBadRequest())
	}
	callerKey(req, next.event)
	resp, err := l.client().Do(req)
	if err != nil {
		return l.door(ctx, next.id, doorBadGateway())
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBuffered+1))
	if err != nil {
		return l.door(ctx, next.id, doorBadGateway())
	}
	if len(body) > MaxBuffered {
		return l.fail(ctx, next.id, errBufferedLimit)
	}
	head := preludeOf(resp)
	answer := doorAnswer{StatusCode: head.StatusCode, Headers: head.Headers, Cookies: head.Cookies, Body: string(body)}
	if !textual(resp.Header.Get("Content-Type"), body) {
		answer.Body, answer.Base64 = base64.StdEncoding.EncodeToString(body), true
	}
	raw, _ := json.Marshal(answer)
	if len(raw) > MaxBuffered {
		return l.fail(ctx, next.id, errBufferedLimit)
	}
	return l.post(ctx, next.id, "/response", jsonType, raw, nil)
}

// callerKey passes on the guard key a front door caller sent in Authorization, the header every Baori client uses.
// Unlike the function address, where IAM signing owns Authorization and the key travels in proxied.KeyHeader, the
// front door carries no signature there. A key sent in proxied.KeyHeader still wins when both are sent.
func callerKey(req *http.Request, e event) {
	if req.Header.Get("Authorization") != "" {
		return
	}
	if key := e.header("Authorization"); key != "" {
		req.Header.Set("Authorization", key)
	}
}

// door posts one buffered front door answer.
func (l Loop) door(ctx context.Context, id string, answer doorAnswer) error {
	raw, _ := json.Marshal(answer)
	return l.post(ctx, id, "/response", jsonType, raw, nil)
}

// textual says whether a body can travel as text: valid UTF-8 of a text, JSON, XML, JavaScript or form content type,
// or with no content type at all. Anything else is sent base64-encoded with isBase64Encoded set.
func textual(contentType string, body []byte) bool {
	if !utf8.Valid(body) {
		return false
	}
	if contentType == "" {
		return true
	}
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	if strings.HasPrefix(media, "text/") {
		return true
	}
	for _, word := range []string{"json", "xml", "javascript", "x-www-form-urlencoded"} {
		if strings.Contains(media, word) {
			return true
		}
	}
	return false
}
