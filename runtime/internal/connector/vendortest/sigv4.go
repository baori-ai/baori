package vendortest

import (
	"crypto/hmac"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// ErrSignature marks a request whose AWS Signature Version 4 the fixture recomputed and found wrong.
var ErrSignature = errors.New("the signature does not match")

// SigV4 checks a request as S3 does: it reads the Authorization header, recomputes the signature from the secret
// over the request it received, and compares the two. It accepts nothing it cannot recompute.
type SigV4 struct {
	AccessKey string
	Secret    string
	Region    string
	Service   string
}

// Verify gives nil only for a request signed with this key, in this region and service, over what was received.
func (v SigV4) Verify(seen Seen) error {
	parsed, at, err := v.scoped(seen)
	if err != nil {
		return err
	}
	headers, ok := signedHeaders(seen, parsed.Headers)
	query, err := url.ParseQuery(seen.Query)
	if !ok || err != nil {
		return ErrSignature
	}
	want := sigv4.Sign(sigv4.Scope{
		AccessKey: v.AccessKey, Secret: v.Secret, Region: v.Region, Service: v.Service, Time: at,
	}, sigv4.Request{
		Method: seen.Method, Path: sigv4.EncodePath(seen.Path), Query: sigv4.CanonicalQuery(query),
		Headers: headers, PayloadHash: sigv4.Hash(seen.Body),
	})
	if !hmac.Equal([]byte(want.Signature), []byte(parsed.Signature)) {
		return ErrSignature
	}
	return nil
}

// scoped reads the Authorization header and the signing time, and refuses another key, region, service or day, or a
// body whose hash is not the one sent.
func (v SigV4) scoped(seen Seen) (sigv4.Parsed, time.Time, error) {
	parsed, err := sigv4.Parse(seen.Header.Get("Authorization"))
	if err != nil {
		return parsed, time.Time{}, err
	}
	stamp := seen.Header.Get(sigv4.HeaderDate)
	at, err := time.Parse(sigv4.TimeFormat, stamp)
	if err != nil || parsed.AccessKey != v.AccessKey || parsed.Region != v.Region || parsed.Service != v.Service ||
		parsed.Date != stamp[:8] || seen.Header.Get(sigv4.HeaderContentSHA256) != sigv4.Hash(seen.Body) {
		return parsed, at, ErrSignature
	}
	return parsed, at, nil
}

// signedHeaders reads each header the signature names from the request, and refuses one that is missing, a host
// left out, or an x-amz or content-md5 header sent and not signed, which S3 refuses as HeadersNotSigned.
func signedHeaders(seen Seen, names []string) (map[string]string, bool) {
	headers := map[string]string{}
	for _, name := range names {
		value := seen.Header.Get(name)
		if name == "host" {
			value = seen.Host
		}
		if value == "" {
			return nil, false
		}
		headers[name] = value
	}
	for name := range seen.Header {
		lower := strings.ToLower(name)
		if _, signed := headers[lower]; (strings.HasPrefix(lower, "x-amz-") || lower == "content-md5") && !signed {
			return nil, false
		}
	}
	_, hosted := headers["host"]
	return headers, hosted
}

// forbidden answers a request whose signature failed as S3 does, 403 with its XML error, and carries nothing out
// even under an idempotency key used before.
func forbidden() Answer {
	return Answer{
		Status: http.StatusForbidden, Busy: true, Header: map[string]string{"Content-Type": "application/xml"},
		Body: `<?xml version="1.0" encoding="UTF-8"?><Error><Code>SignatureDoesNotMatch</Code></Error>`,
	}
}
