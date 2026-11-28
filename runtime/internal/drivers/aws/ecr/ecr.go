// Package ecr fetches the registry credential the deploy pushes the agent image with: one GetAuthorizationToken call
// on the driver's own Signature Version 4 client, so the endpoint seam, the local-only test guard and the retries are
// the ones every AWS client of the driver has. The token is a 12 hour credential: it is held in process memory in a
// Token that prints as redacted, and it is never put in an error, a log line or an argument.
//
// The AWS pages the rights and the call come from, each read on 2026-11-28:
//   - https://docs.aws.amazon.com/AmazonECR/latest/APIReference/API_GetAuthorizationToken.html: the call takes no
//     resource and returns authorizationData of authorizationToken (base64 of "AWS:<password>"), expiresAt and
//     proxyEndpoint; the token is valid for 12 hours.
//   - https://docs.aws.amazon.com/AmazonECR/latest/userguide/image-push-iam.html: pushing to one repository needs
//     ecr:CompleteLayerUpload, UploadLayerPart, InitiateLayerUpload, BatchCheckLayerAvailability, PutImage and
//     BatchGetImage on the repository ARN, and ecr:GetAuthorizationToken on "*" in its own statement.
//   - https://docs.aws.amazon.com/lambda/latest/dg/images-create.html: the caller that creates a function from an
//     image needs ecr:SetRepositoryPolicy, GetRepositoryPolicy, BatchGetImage and GetDownloadUrlForLayer on the
//     repository; in the same account either the caller's policy or the repository policy may allow the pull.
package ecr

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// The signing name, the host in the regional address, and the JSON protocol of the registry API.
const (
	Service  = "ecr"
	Host     = "api.ecr"
	target   = "AmazonEC2ContainerRegistry_V20150921.GetAuthorizationToken"
	version  = "1.1"
	redacted = "[ecr token redacted]"
)

// ErrToken refuses an answer that holds no usable registry credential.
var ErrToken = errors.New("the registry did not give a usable authorization token")

// Client is the registry API.
type Client struct {
	Call *call.Client
}

// Token is a registry credential held in memory. It prints as redacted whatever verb formats it.
type Token struct {
	user, password string
	// Endpoint is the registry address the token is for, such as https://<account>.dkr.ecr.<region>.amazonaws.com.
	Endpoint string
	// Expires is when the credential stops working.
	Expires time.Time
}

// String is redacted, so a token is never printed by accident.
func (Token) String() string { return redacted }

// GoString is redacted too.
func (Token) GoString() string { return redacted }

// MarshalJSON is redacted: a token never enters a log line or a run record.
func (Token) MarshalJSON() ([]byte, error) { return json.Marshal(redacted) }

// Auth is the value of the X-Registry-Auth header of the Docker Engine API: base64 URL encoding of the JSON of the
// user name, the password and the registry address. The caller holds it in memory only.
func (t Token) Auth() string {
	text, _ := json.Marshal(map[string]string{
		"username": t.user, "password": t.password, "serveraddress": t.Endpoint,
	})
	return base64.URLEncoding.EncodeToString(text)
}

// Token fetches the credential of the caller's own registry.
func (c Client) Token(ctx context.Context) (Token, error) {
	var answer struct {
		Data []struct {
			Token    string  `json:"authorizationToken"`
			Expires  float64 `json:"expiresAt"`
			Endpoint string  `json:"proxyEndpoint"`
		} `json:"authorizationData"`
	}
	if err := c.Call.JSON(ctx, version, target, struct{}{}, &answer); err != nil {
		return Token{}, err
	}
	if len(answer.Data) == 0 {
		return Token{}, fmt.Errorf("%w: the answer held no authorization data; check the credentials may call "+
			"ecr:GetAuthorizationToken", ErrToken)
	}
	data := answer.Data[0]
	raw, err := base64.StdEncoding.DecodeString(data.Token)
	user, password, found := strings.Cut(string(raw), ":")
	if err != nil || !found || user == "" || password == "" || data.Endpoint == "" {
		return Token{}, fmt.Errorf("%w: the token is not base64 of user:password with a registry address; retry, "+
			"and report it if it repeats", ErrToken)
	}
	whole, fraction := int64(data.Expires), data.Expires-float64(int64(data.Expires))
	return Token{
		user: user, password: password, Endpoint: data.Endpoint,
		Expires: time.Unix(whole, int64(fraction*1e9)).UTC(),
	}, nil
}
