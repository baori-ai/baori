// Package assume takes on the customer's own AWS role for one gate call. Every call sends its own STS AssumeRole
// request to the regional STS host, carrying the customer's external id and asking for the shortest session AWS gives,
// fifteen minutes. The temporary key, secret and session token are handed back only inside a reader the caller builds
// its AWS driver from for that one call: nothing is cached, logged or reported, and a refusal builds no driver.
package assume

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The refusal codes a gate call reports when the role is not given or cannot be assumed.
const (
	CodeMissing = "location-role-missing"
	CodeRefused = "location-role-refused"
)

// The settings the role is read from; named in errors, never their values.
const (
	KeyRoleARN    = "BAORI_LOCATION_ROLE_ARN"
	KeyExternalID = "BAORI_LOCATION_EXTERNAL_ID"
)

// SessionSeconds is the session asked for: 900 seconds, the shortest AssumeRole allows.
const SessionSeconds = 900

const (
	apiVersion   = "2011-06-15"
	host         = "sts"
	signingName  = "sts"
	sessionLimit = 64
	namePrefix   = "baori-"
)

// ErrMissing refuses a gate call when the role ARN or the external id is not set. Its text is CodeMissing.
var ErrMissing = errors.New(CodeMissing)

// ErrRefused refuses a gate call when STS does not hand back the role's credentials. Its text is CodeRefused.
var ErrRefused = errors.New(CodeRefused)

// Role is the customer's role and what the AssumeRole call is sent with.
type Role struct {
	// ARN is the role the gate takes on, from BAORI_LOCATION_ROLE_ARN.
	ARN string
	// ExternalID is the customer's external id, from BAORI_LOCATION_EXTERNAL_ID, sent on every call.
	ExternalID string
	// Env is the connector's environment: the base AWS credentials that sign the AssumeRole call, the endpoint seam
	// and every other setting the driver reads. The reader Credentials gives answers every key but the three AWS
	// credential keys from it.
	Env func(string) string
	// HTTP sends the call; nil is the shared client with a thirty second timeout.
	HTTP *http.Client
	// Clock signs the call; nil is the system clock.
	Clock scheduler.Clock
}

type answer struct {
	Access string `xml:"AssumeRoleResult>Credentials>AccessKeyId"`
	Secret string `xml:"AssumeRoleResult>Credentials>SecretAccessKey"`
	Token  string `xml:"AssumeRoleResult>Credentials>SessionToken"`
}

// Credentials assumes the role in region for one gate call, with the session name, and gives the environment reader
// the AWS driver is built from: the three AWS credential keys answer the temporary credentials and every other key
// answers Role.Env. Each call asks STS again; nothing is kept. A role not given is ErrMissing naming the setting; any
// STS refusal or unreadable answer is ErrRefused, naming the AWS error code and never a value.
func (r Role) Credentials(ctx context.Context, region, sessionName string) (func(string) string, error) {
	if strings.TrimSpace(r.ARN) == "" {
		return nil, fmt.Errorf("%w: %s is not set, so the customer's role cannot be assumed", ErrMissing, KeyRoleARN)
	}
	if strings.TrimSpace(r.ExternalID) == "" {
		return nil, fmt.Errorf("%w: %s is not set, so the customer's role cannot be assumed", ErrMissing,
			KeyExternalID)
	}
	if strings.TrimSpace(region) == "" {
		return nil, fmt.Errorf("%w: no region was given for the STS call", ErrRefused)
	}
	var got answer
	err := r.client(region).Query(ctx, apiVersion, url.Values{
		"Action": {"AssumeRole"}, "RoleArn": {r.ARN}, "ExternalId": {r.ExternalID},
		"RoleSessionName": {SessionName(sessionName)}, "DurationSeconds": {strconv.Itoa(SessionSeconds)},
	}, &got)
	if err != nil {
		return nil, fmt.Errorf("%w: STS did not assume the role in %s: %w", ErrRefused, KeyRoleARN, err)
	}
	if got.Access == "" || got.Secret == "" || got.Token == "" {
		return nil, fmt.Errorf("%w: STS answered without the role's key, secret and session token", ErrRefused)
	}
	return r.reader(got), nil
}

// client is the STS client of the region: the regional host https://sts.<region>.amazonaws.com, or the endpoint
// seam when it is set, signed for that region with the connector's base credentials. A refusal is final at once.
func (r Role) client(region string) *call.Client {
	return &call.Client{
		Settings: aws.From(r.Env, region), Host: host, Service: signingName, Credentials: r.env(),
		HTTP: r.HTTP, Clock: r.Clock, Retry: call.Retry{Attempts: 1},
	}
}

func (r Role) env() func(string) string {
	if r.Env == nil {
		return func(string) string { return "" }
	}
	return r.Env
}

// reader answers the temporary credentials for the three AWS credential keys and the connector's environment for
// every other key.
func (r Role) reader(got answer) func(string) string {
	base := r.env()
	return func(key string) string {
		switch key {
		case call.KeyAccess:
			return got.Access
		case call.KeySecret:
			return got.Secret
		case call.KeyToken:
			return got.Token
		default:
			return base(key)
		}
	}
}

// SessionName is the AssumeRole session name naming the location: "baori-" and the location, with every character
// STS refuses turned to a dash, at most 64 characters, so the customer's CloudTrail shows which location acted.
func SessionName(location string) string {
	var name strings.Builder
	name.WriteString(namePrefix)
	for _, char := range location {
		if allowed(char) {
			name.WriteRune(char)
		} else {
			name.WriteByte('-')
		}
	}
	out := name.String()
	if len(out) > sessionLimit {
		out = out[:sessionLimit]
	}
	return out
}

// allowed says whether STS accepts the character in a session name: letters, digits and _+=,.@-.
func allowed(char rune) bool {
	switch {
	case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
		return true
	default:
		return strings.ContainsRune("_+=,.@-", char)
	}
}
