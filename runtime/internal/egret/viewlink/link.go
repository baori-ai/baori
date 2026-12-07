// Package viewlink is the viewing link of I27 (FR-38): the server page GET /_baori/v1/view that Egret opens in a
// window and hands a link by postMessage, and POST /_baori/v1/view, which takes that link only in the Baori-View-Link
// header with a server-passkey assertion bound to its nonce. A link is verified under Egret's pinned statement key,
// works once, lives at most 60 seconds (5 seconds of clock skew allowed) and opens only for a person in the current
// trust policy. It answers the reach names of the environment from the people store, and every view,
// answered or refused, is logged with ids and codes alone and counted.
package viewlink

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The time rules of a link: it lives at most MaxLife after it was issued, and the server allows Skew either way.
const (
	MaxLife = 60 * time.Second
	Skew    = 5 * time.Second
)

// The purposes a link is minted for: the people of the environment's reach, the comparison of an environment with
// production, and the shadow sample runs. A link opens only the page of its own purpose, so a names link never opens
// the comparison and the other way round.
const (
	PurposeNames   = "names"
	PurposeCompare = "compare"
	PurposeSamples = "samples"
)

// purposeRetired is the purpose of the retired "changed by the AI" diff (EF-08): a link minted for it is refused with
// view-link-purpose-retired.
const purposeRetired = "changes"

// headerLimit is the longest Baori-View-Link value read: the base64url of an envelope of a page body at most.
func headerLimit() int {
	return dsse.HeaderLimit(int(chain.PageMaxBody))
}

// The patterns of view-link.json the server checks after the signature passes.
var (
	noncePattern       = regexp.MustCompile(`^[A-Za-z0-9_-]{22,128}$`)
	personPattern      = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)
	environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	serverPattern      = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

// StatementKeys gives Egret's statement keys in force, the keys pinned for this server and any rotation applied. A
// link signed by any other key is view-link-bad.
type StatementKeys func(ctx context.Context) ([]dsse.Key, error)

// Link is a verified viewing link: the view-link.json payload and its two times read.
type Link struct {
	contract.ViewLink
	Issued  time.Time
	Expires time.Time
}

// readLink decodes the header value, verifies the envelope under the statement keys and reads the closed payload.
// Nothing reads the payload before the signature passes. Any failure is view-link-bad, except an error reading the
// keys, which is a server failure.
func readLink(ctx context.Context, keys StatementKeys, server, purpose, header string) (Link, error) {
	raw, err := dsse.BundleFromHeader(header, headerLimit())
	if err != nil {
		return Link{}, chain.Refuse(chain.CodeViewLinkBad)
	}
	pinned, err := keys(ctx)
	if err != nil {
		return Link{}, err
	}
	set, err := dsse.NewKeySet(pinned...)
	if err != nil || len(pinned) == 0 {
		return Link{}, chain.Refuse(chain.CodeViewLinkBad)
	}
	payload, err := dsse.NewVerifier(set).Verify(raw, dsse.PayloadTypeC9ViewLink)
	if err != nil {
		return Link{}, chain.Refuse(chain.CodeViewLinkBad)
	}
	var link Link
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&link.ViewLink) != nil {
		return Link{}, chain.Refuse(chain.CodeViewLinkBad)
	}
	if err := checkShape(link.ViewLink, server, purpose); err != nil {
		return Link{}, err
	}
	issued, issuedErr := time.Parse(time.RFC3339, string(link.IssuedAt))
	expires, expiresErr := time.Parse(time.RFC3339, string(link.ExpiresAt))
	if issuedErr != nil || expiresErr != nil {
		return Link{}, chain.Refuse(chain.CodeViewLinkBad)
	}
	link.Issued, link.Expires = issued, expires
	return link, nil
}

// checkShape refuses a link for the retired changes purpose with view-link-purpose-retired, and any other link out
// of shape, or minted for another purpose than the page's, with view-link-bad.
func checkShape(link contract.ViewLink, server, purpose string) error {
	if link.Purpose == purposeRetired {
		return chain.Refuse(chain.CodeViewLinkPurposeRetired)
	}
	if !shaped(link, server, purpose) {
		return chain.Refuse(chain.CodeViewLinkBad)
	}
	return nil
}

// shaped checks the view-link.json fields a schema names: the nonce, the person id, the environment, the purpose and
// the audience server, which must be this server. The purpose must be the one the page serves.
func shaped(link contract.ViewLink, server, purpose string) bool {
	return noncePattern.MatchString(link.Nonce) && personPattern.MatchString(link.Person) &&
		environmentPattern.MatchString(link.Environment) &&
		link.Purpose == purpose &&
		serverPattern.MatchString(link.Audience.Server) && link.Audience.Server == server && link.Audience.Project != ""
}

// timely checks the time rules at now: a link that lives longer than MaxLife, or is read more than Skew after it
// expired, is view-link-expired; one issued more than Skew ahead of now, or expiring before it was issued, is
// view-link-bad.
func (l Link) timely(now time.Time) error {
	switch {
	case !l.Expires.After(l.Issued) || l.Issued.After(now.Add(Skew)):
		return chain.Refuse(chain.CodeViewLinkBad)
	case l.Expires.Sub(l.Issued) > MaxLife || now.After(l.Expires.Add(Skew)):
		return chain.Refuse(chain.CodeViewLinkExpired)
	default:
		return nil
	}
}

// keptUntil is how long a spent nonce is remembered: until the link could no longer pass the time rules.
func (l Link) keptUntil() time.Time {
	return l.Expires.Add(Skew)
}
