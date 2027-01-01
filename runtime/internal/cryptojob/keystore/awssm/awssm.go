// Package awssm keeps Baori's own keys in AWS Secrets Manager (FR-17, chief ruling C11): one secret per key id, made
// once with CreateSecret, and announce or retire markers added as tags with TagResource. It never calls
// PutSecretValue, UpdateSecret or DeleteSecret, and the guard's role is granted none of them, so a stored key cannot
// be replaced or removed through the key store. Records are read with GetSecretValue, markers and ids with
// ListSecrets.
//
// The package satisfies keystore.Backend without importing it: a create on a known id answers an error matching
// fs.ErrExist, and a read of an unknown id one matching fs.ErrNotExist. No key material is ever in an error.
//
// API reference: https://docs.aws.amazon.com/secretsmanager/latest/apireference/API_Operations.html
package awssm

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Prefix starts the name of every key secret; the guard's role may create and tag secrets only under it.
const Prefix = "baori/keys/"

const (
	jsonVersion = "1.1"
	target      = "secretsmanager."
	exists      = "ResourceExistsException"
	notFound    = "ResourceNotFoundException"
	// tagID names the key id on its secret; markerTag starts each marker's tag key.
	tagID     = "baori:key-id"
	markerTag = "baori:marker:"
	// maxMarker keeps a marker's base64 within the 256-character tag value limit.
	maxMarker  = 180
	maxResults = 100
	// colon stands in for the ':' of a key id, which a secret name cannot hold.
	colon = "@"
)

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,63}$`)
	prefixPattern = regexp.MustCompile(`^baori/keys/([A-Za-z0-9_+=.@-]+/)*$`)
)

// ErrSecrets refuses a key secret call that cannot be made.
var ErrSecrets = errors.New("the key secrets cannot be used")

// Secrets is the Secrets Manager backend under one name prefix.
type Secrets struct {
	call   *call.Client
	prefix string
}

// New is the backend over a Secrets Manager client, under prefix: Prefix, optionally followed by an environment's
// own folder such as "baori/keys/production/".
func New(c *call.Client, prefix string) (*Secrets, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: no Secrets Manager client is given", ErrSecrets)
	}
	if !prefixPattern.MatchString(prefix) {
		return nil, fmt.Errorf("%w: the prefix %q does not start with %s and end with /", ErrSecrets, prefix, Prefix)
	}
	return &Secrets{call: c, prefix: prefix}, nil
}

func (s *Secrets) name(id cryptojob.KeyID) (string, error) {
	if !idPattern.MatchString(string(id)) {
		return "", fmt.Errorf("%w: key id %q is not 1 to 64 characters of letters, digits and :._-", ErrSecrets, id)
	}
	return s.prefix + strings.ReplaceAll(string(id), ":", colon), nil
}

func (s *Secrets) do(ctx context.Context, operation string, in, out any) error {
	return s.call.JSON(ctx, jsonVersion, target+operation, in, out)
}

type tag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

// token is a fresh idempotency token for one Create: the client's own retries resend it, so a retried call makes
// one secret, while a second Create of the same id is refused as existing.
func token() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	return t[0:8] + "-" + t[8:12] + "-" + t[12:16] + "-" + t[16:20] + "-" + t[20:32]
}

// Create makes the key's secret once with CreateSecret; a secret already there is never touched.
func (s *Secrets) Create(ctx context.Context, id cryptojob.KeyID, record []byte) error {
	name, err := s.name(id)
	if err != nil {
		return err
	}
	err = s.do(ctx, "CreateSecret", map[string]any{
		"Name": name, "SecretBinary": record, "ClientRequestToken": token(),
		"Description": "A Baori key. It is never replaced or deleted.",
		"Tags":        []tag{{Key: tagID, Value: string(id)}},
	}, nil)
	switch {
	case call.Is(err, exists):
		return fmt.Errorf("key %s is already in Secrets Manager: %w", id, fs.ErrExist)
	case err != nil:
		return fmt.Errorf("%w: key %s cannot be created: %w", ErrSecrets, id, err)
	}
	return nil
}

// Append adds a marker as a tag whose key is a digest of the marker, so a retried append adds nothing new and no
// marker ever replaces another.
func (s *Secrets) Append(ctx context.Context, id cryptojob.KeyID, marker []byte) error {
	name, err := s.name(id)
	if err != nil {
		return err
	}
	if len(marker) == 0 || len(marker) > maxMarker {
		return fmt.Errorf("%w: a marker of key %s must be 1 to %d bytes", ErrSecrets, id, maxMarker)
	}
	sum := sha256.Sum256(marker)
	err = s.do(ctx, "TagResource", map[string]any{
		"SecretId": name,
		"Tags":     []tag{{Key: markerTag + hex.EncodeToString(sum[:8]), Value: base64.StdEncoding.EncodeToString(marker)}},
	}, nil)
	switch {
	case call.Is(err, notFound):
		return fmt.Errorf("key %s is not in Secrets Manager: %w", id, fs.ErrNotExist)
	case err != nil:
		return fmt.Errorf("%w: a marker of key %s cannot be written: %w", ErrSecrets, id, err)
	}
	return nil
}

type listed struct {
	Name string `json:"Name"`
	Tags []tag  `json:"Tags"`
}

// list gives every key secret whose name starts with prefix.
func (s *Secrets) list(ctx context.Context, prefix string) ([]listed, error) {
	out := []listed{}
	next := ""
	for {
		in := map[string]any{
			"MaxResults": maxResults,
			"Filters":    []map[string]any{{"Key": "name", "Values": []string{prefix}}},
		}
		if next != "" {
			in["NextToken"] = next
		}
		var page struct {
			SecretList []listed `json:"SecretList"`
			NextToken  string   `json:"NextToken"`
		}
		if err := s.do(ctx, "ListSecrets", in, &page); err != nil {
			return nil, fmt.Errorf("%w: the key secrets cannot be listed: %w", ErrSecrets, err)
		}
		for _, secret := range page.SecretList {
			if strings.HasPrefix(secret.Name, prefix) {
				out = append(out, secret)
			}
		}
		if page.NextToken == "" {
			return out, nil
		}
		next = page.NextToken
	}
}

// Read gives a key's record from its secret value and its markers from its tags, in tag key order.
func (s *Secrets) Read(ctx context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	name, err := s.name(id)
	if err != nil {
		return nil, nil, err
	}
	var got struct {
		SecretBinary []byte `json:"SecretBinary"`
	}
	err = s.do(ctx, "GetSecretValue", map[string]string{"SecretId": name}, &got)
	switch {
	case call.Is(err, notFound):
		return nil, nil, fmt.Errorf("key %s is not in Secrets Manager: %w", id, fs.ErrNotExist)
	case err != nil:
		return nil, nil, fmt.Errorf("%w: key %s cannot be read: %w", ErrSecrets, id, err)
	case len(got.SecretBinary) == 0:
		return nil, nil, fmt.Errorf("%w: the secret of key %s is empty", ErrSecrets, id)
	}
	secrets, err := s.list(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	markers, err := markersOf(id, name, secrets)
	if err != nil {
		return nil, nil, err
	}
	return got.SecretBinary, markers, nil
}

// markersOf reads the marker tags of the secret named name, in tag key order.
func markersOf(id cryptojob.KeyID, name string, secrets []listed) ([][]byte, error) {
	tags := []tag{}
	for _, secret := range secrets {
		if secret.Name == name {
			tags = secret.Tags
		}
	}
	slices.SortFunc(tags, func(a, b tag) int { return strings.Compare(a.Key, b.Key) })
	markers := [][]byte{}
	for _, t := range tags {
		if !strings.HasPrefix(t.Key, markerTag) {
			continue
		}
		marker, err := base64.StdEncoding.DecodeString(t.Value)
		if err != nil {
			return nil, fmt.Errorf("%w: a marker tag of key %s is damaged", ErrSecrets, id)
		}
		markers = append(markers, marker)
	}
	return markers, nil
}

// IDs lists the key ids under the prefix.
func (s *Secrets) IDs(ctx context.Context) ([]cryptojob.KeyID, error) {
	secrets, err := s.list(ctx, s.prefix)
	if err != nil {
		return nil, err
	}
	ids := []cryptojob.KeyID{}
	for _, secret := range secrets {
		rest := strings.TrimPrefix(secret.Name, s.prefix)
		id := cryptojob.KeyID(strings.ReplaceAll(rest, colon, ":"))
		if !strings.Contains(rest, "/") && idPattern.MatchString(string(id)) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// Check is the start-up check (FR-18): the folder must hold every key id the stored data names, such as the ids in the
// re-lock progress record. It answers in one sentence, which says what to do.
func (s *Secrets) Check(ctx context.Context, named []cryptojob.KeyID) error {
	missing := []string{}
	for _, id := range named {
		_, _, err := s.Read(ctx, id)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err != nil {
			missing = append(missing, string(id))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("%w: Secrets Manager holds no key %s under %s, and stored data was sealed or signed under it; "+
		"before starting, copy the secret of each such key there from the folder it was made in, which is %s for an "+
		"environment that had no folder of its own", ErrSecrets, strings.Join(missing, ", "), s.prefix, Prefix)
}
