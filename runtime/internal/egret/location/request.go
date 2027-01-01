package location

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// signed is one verified location request: the document, the digest of its payload and who signed it.
type signed struct {
	doc    contract.LocationRequest
	digest string
	by     seams.SignedBy
}

// read reads and verifies the signed location request in the body, or gives the refusal code. A body that does not
// read, is not a Sigstore bundle of the location-request payload type, or carries no signature is bad-bundle (an
// unsigned caller); a signature no key of the current trust policy made is signer-not-trusted; a document that is not
// a location request, or names a key, a secret or any field the contract does not know, is bad-bundle.
func read(r *http.Request, signers seams.PolicySigners) (signed, string) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		if chain.IsTooLarge(err) {
			return signed{}, chain.CodeBodyTooLarge
		}
		return signed{}, chain.CodeBadBundle
	}
	payload, ok := signedPayload(raw, dsse.PayloadTypeLocationRequest)
	if !ok {
		return signed{}, chain.CodeBadBundle
	}
	if signers == nil {
		return signed{}, chain.CodeSignerNotTrusted
	}
	by, err := signers(r.Context(), raw, dsse.PayloadTypeLocationRequest)
	if err != nil {
		return signed{}, signerCode(err)
	}
	var doc contract.LocationRequest
	if !shaped("location-request", payload) || !road.Strict(payload, &doc) {
		return signed{}, chain.CodeBadBundle
	}
	return signed{doc: doc, digest: digestOf(payload), by: by}, ""
}

// signedPayload reads the payload of a Sigstore bundle of a payload type that carries at least one signature, before
// the signature is verified.
func signedPayload(bundle []byte, pt dsse.PayloadType) ([]byte, bool) {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || envelope.PayloadType != string(pt) || len(envelope.Signatures) == 0 {
		return nil, false
	}
	return dsse.StrictBase64(envelope.Payload)
}

// signerCode is the refusal of a signature check that failed: signer-not-trusted for a named refusal, and
// state-not-writable when the policy in force could not be read.
func signerCode(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return chain.CodeSignerNotTrusted
	}
	return chain.CodeStateNotWritable
}

// inWindow reports whether a request is inside its life, by the rules of a pinned road request: issued no later than
// now plus the skew, not yet past its expiry plus the skew, and never living longer than 300 seconds.
func inWindow(doc contract.LocationRequest, now time.Time) bool {
	return road.InWindow(doc.IssuedAt, doc.ExpiresAt, now)
}

// expiry is the time after which a request is refused as expired whatever else, the time its replay mark may go.
func expiry(doc contract.LocationRequest) time.Time {
	expires, err := time.Parse(time.RFC3339Nano, string(doc.ExpiresAt))
	if err != nil {
		return time.Time{}
	}
	return expires.Add(road.RequestSkew)
}

// named gives the environment of the request with a name, and whether the request names it.
func named(doc contract.LocationRequest, name string) (contract.LocationRequestLocationEnvironmentDef, bool) {
	for _, environment := range doc.Environments {
		if environment.Name == name {
			return environment, true
		}
	}
	return contract.LocationRequestLocationEnvironmentDef{}, false
}

// digestOf is the sha256 digest of the signed payload, the digest the audit names.
func digestOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// mediaIs reports whether a Content-Type header names the Sigstore bundle media type.
func mediaIs(header string) bool {
	media, _, err := mime.ParseMediaType(header)
	return err == nil && strings.EqualFold(media, dsse.BundleMediaType)
}

// checker is the writer contract checker the requests are validated with, compiled once. Checking takes a lock, as
// the compiler behind it is not safe for use by many requests at once.
var (
	checker = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
		return contract.New(contract.Writer)
	})
	checkerMu sync.Mutex //nolint:gochecknoglobals // guards checker
)

// shaped checks a payload against a writer schema, such as location-request.json, which refuses a key-named field by
// its property names.
func shaped(schema string, payload []byte) bool {
	c, err := checker()
	if err != nil {
		return false
	}
	checkerMu.Lock()
	defer checkerMu.Unlock()
	return c.CheckBytes(schema, "", payload) == nil
}

// environmentOf is the environment an attach asks the driver for: the location is its application, so two locations
// never share one, and one this gate attached before in the same account and region keeps the id it has.
func (h handler) environmentOf(doc contract.LocationRequest, asked contract.LocationRequestLocationEnvironmentDef) (
	drivers.Environment, error,
) {
	environment := drivers.Environment{
		Name: asked.Name, Company: h.o.Company, Application: doc.Location, Tags: environmentTags(asked),
	}
	if h.o.Attached == nil {
		return environment, nil
	}
	held, found, err := h.o.Attached.Of(doc.Location, asked.Name)
	if found && held.Account == doc.Account && held.Region == doc.Region {
		environment.Attached = held.EnvironmentID
	}
	return environment, err
}

// ownerCode asks the driver, before anything is written, whose the environment is, and gives the refusal code.
func ownerCode(
	ctx context.Context, driver drivers.Driver, place drivers.Location, environment drivers.Environment,
) string {
	checker, ok := driver.(drivers.OwnerChecker)
	if !ok {
		return ""
	}
	return attachCode(checker.CheckOwner(ctx, place, environment))
}

// attachCode is the refusal of an attach the driver would not do: location-environment-unclaimed for an environment
// with no owner, location-environment-shared for one another application has, and location-driver-failed otherwise.
func attachCode(err error) string {
	switch {
	case errors.Is(err, drivers.ErrUnclaimed):
		return chain.CodeLocationUnclaimed
	case errors.Is(err, drivers.ErrOtherOwner):
		return chain.CodeLocationShared
	}
	return codeOf(err)
}

// Sharing gives the attachments that hold the environment an attachment names, its own among them: more than one when
// two locations were given one environment before an environment knew its location.
func (a *AttachedFiles) Sharing(attachment Attachment) ([]Attachment, error) {
	return a.matching(func(one Attachment) bool { return one.Ref() == attachment.Ref() })
}

// Named gives the attachments of every environment of a name, one for each location that has one.
func (a *AttachedFiles) Named(environment string) ([]Attachment, error) {
	return a.matching(func(one Attachment) bool { return one.Environment == environment })
}

// All gives every attachment of the gate.
func (a *AttachedFiles) All() ([]Attachment, error) {
	return a.matching(func(Attachment) bool { return true })
}

// matching reads every record, whose name is a sha256 in hex: a file a crash left before its rename has another name. A
// record nobody can read is an error, as it may be the one asked for.
func (a *AttachedFiles) matching(wanted func(Attachment) bool) ([]Attachment, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	files, err := filepath.Glob(filepath.Join(a.Dir, attachedFolder, strings.Repeat("[0-9a-f]", sha256.Size*2)))
	if err != nil {
		return nil, err
	}
	found := []Attachment{}
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return nil, err
		}
		var one Attachment
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, fmt.Errorf("location: the attachment in %s cannot be read: %w", file, err)
		}
		if wanted(one) {
			found = append(found, one)
		}
	}
	return found, nil
}

// sharedSentence names the locations that hold one environment. One attached before the record kept its location's name
// is called another location.
func sharedSentence(location string, sharing []Attachment) string {
	others := []string{}
	for _, one := range sharing {
		if one.Location != "" && one.Location != location {
			others = append(others, one.Location)
		}
	}
	other := "another location"
	if len(others) > 0 {
		other = slices.Min(others)
	}
	return "The locations " + location + " and " + other + " hold one environment, so nothing was changed. Attach one " +
		"of them under another environment name, then drop its old record as docs/drivers/aws.md says."
}

// secretsPathOf gives the secrets path the driver keeps for an attached environment, as its namer names it.
func (o Options) secretsPathOf(location, environment string) []Resource {
	if o.Names == nil || o.Attached == nil {
		return nil
	}
	held, found, err := o.Attached.Of(location, environment)
	if err != nil || !found {
		return nil
	}
	return slices.DeleteFunc(o.Names(held.Ref().Location, held.Ref()), func(one Resource) bool {
		return one.Kind != KindSecretsPath
	})
}
