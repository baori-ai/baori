// Package sigv4 computes AWS Signature Version 4 with the standard library only: the canonical request, the string
// to sign, the derived signing key and the signature, and reads an Authorization header back so a fixture can check
// a signature it recomputes from the secret. It holds no key and makes no call.
package sigv4

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Algorithm is the name AWS gives HMAC-SHA256 Signature Version 4.
const Algorithm = "AWS4-HMAC-SHA256"

// TimeFormat is how x-amz-date writes the signing time.
const TimeFormat = "20060102T150405Z"

const dateFormat = "20060102"

// The headers a signed request carries.
const (
	HeaderDate          = "x-amz-date"
	HeaderContentSHA256 = "x-amz-content-sha256"
)

// ErrAuthorization marks an Authorization header that is not a Signature Version 4 one.
var ErrAuthorization = errors.New("the authorization is not an AWS Signature Version 4 header")

// Scope is who signs, where and when: the access key id and secret, the region, the service and the signing time.
type Scope struct {
	AccessKey string
	Secret    string
	Region    string
	Service   string
	Time      time.Time
	// NoChecksum leaves x-amz-checksum-sha256 out of a signed request with a body, for a service such as the
	// EventBridge Scheduler that does not ask for it. S3 leaves it false.
	NoChecksum bool
}

func (s Scope) credential() string {
	return s.Time.UTC().Format(dateFormat) + "/" + s.Region + "/" + s.Service + "/aws4_request"
}

// Request is what is signed: the method, the canonical path and query as they are sent, every signed header by its
// lowercase name, and the hex SHA-256 of the body.
type Request struct {
	Method      string
	Path        string
	Query       string
	Headers     map[string]string
	PayloadHash string
}

// Signed is a request's signature and the names of the headers it covers, joined by semicolons.
type Signed struct {
	Headers   string
	Signature string
}

// Sign gives the signature of a request in a scope.
func Sign(scope Scope, request Request) Signed {
	names := slices.Sorted(func(yield func(string) bool) {
		for name := range request.Headers {
			if !yield(strings.ToLower(name)) {
				return
			}
		}
	})
	lower := map[string]string{}
	for name, value := range request.Headers {
		lower[strings.ToLower(name)] = strings.Join(strings.Fields(value), " ")
	}
	var headers strings.Builder
	for _, name := range names {
		headers.WriteString(name + ":" + lower[name] + "\n")
	}
	signedHeaders := strings.Join(names, ";")
	canonical := strings.Join([]string{
		request.Method, request.Path, request.Query, headers.String(), signedHeaders, request.PayloadHash,
	}, "\n")
	toSign := strings.Join([]string{
		Algorithm, scope.Time.UTC().Format(TimeFormat), scope.credential(), Hash([]byte(canonical)),
	}, "\n")
	key := mac([]byte("AWS4"+scope.Secret), scope.Time.UTC().Format(dateFormat))
	for _, part := range []string{scope.Region, scope.Service, "aws4_request"} {
		key = mac(key, part)
	}
	return Signed{Headers: signedHeaders, Signature: hex.EncodeToString(mac(key, toSign))}
}

// Authorization is the header value that carries a signature.
func Authorization(scope Scope, signed Signed) string {
	return fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s", Algorithm, scope.AccessKey,
		scope.credential(), signed.Headers, signed.Signature)
}

func mac(key []byte, data string) []byte {
	sum := hmac.New(sha256.New, key)
	sum.Write([]byte(data))
	return sum.Sum(nil)
}

// Hash is the lowercase hex SHA-256 of a body.
func Hash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// Encode percent-encodes every byte but the unreserved letters, digits, hyphen, dot, underscore and tilde, in
// uppercase hex, as Signature Version 4 encodes a name or a value.
func Encode(text string) string {
	var out strings.Builder
	for _, b := range []byte(text) {
		if b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || strings.IndexByte("-._~", b) >= 0 {
			out.WriteByte(b)
			continue
		}
		fmt.Fprintf(&out, "%%%02X", b)
	}
	return out.String()
}

// EncodePath encodes each segment of a decoded path once, keeping the slashes, as S3 takes its canonical path.
func EncodePath(path string) string {
	segments := strings.Split(path, "/")
	for at, segment := range segments {
		segments[at] = Encode(segment)
	}
	return strings.Join(segments, "/")
}

// CanonicalQuery writes the query each name and value encoded, sorted by name and then by value.
func CanonicalQuery(values url.Values) string {
	pairs := make([]string, 0, len(values))
	for name, held := range values {
		for _, value := range held {
			pairs = append(pairs, Encode(name)+"="+Encode(value))
		}
	}
	slices.Sort(pairs)
	return strings.Join(pairs, "&")
}

// Parsed is an Authorization header read back: the access key id, the scope's date, region and service, the signed
// header names and the signature.
type Parsed struct {
	AccessKey string
	Date      string
	Region    string
	Service   string
	Headers   []string
	Signature string
}

// Parse reads a Signature Version 4 Authorization header.
func Parse(authorization string) (Parsed, error) {
	rest, found := strings.CutPrefix(authorization, Algorithm+" ")
	if !found {
		return Parsed{}, ErrAuthorization
	}
	fields := map[string]string{}
	for part := range strings.SplitSeq(rest, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		fields[name] = value
	}
	credential := strings.Split(fields["Credential"], "/")
	if len(credential) != 5 || credential[4] != "aws4_request" || fields["SignedHeaders"] == "" ||
		fields["Signature"] == "" {
		return Parsed{}, ErrAuthorization
	}
	return Parsed{
		AccessKey: credential[0], Date: credential[1], Region: credential[2], Service: credential[3],
		Headers: strings.Split(fields["SignedHeaders"], ";"), Signature: fields["Signature"],
	}, nil
}
