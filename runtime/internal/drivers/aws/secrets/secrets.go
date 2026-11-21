// Package secrets is the secrets path of an environment in AWS Secrets Manager: it creates the memory key once with an
// idempotency token so a retried create makes one secret and never replaces a key, and reads secrets by name as a
// secrets.Source, so the guard's one reader finds them before the environment. No value is ever put in an error.
package secrets

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/memory"
	guardsecrets "github.com/baori-ai/baori/runtime/internal/secrets"
)

// Service is the signing name and host of Secrets Manager.
const Service = "secretsmanager"

const (
	jsonVersion = "1.1"
	targetOf    = "secretsmanager."
	exists      = "ResourceExistsException"
	notFound    = "ResourceNotFoundException"
	readTimeout = 10 * time.Second
	keyBytes    = 32
)

// Client is the Secrets Manager API.
type Client struct {
	Call *call.Client
}

func (c Client) do(ctx context.Context, operation string, in, out any) error {
	return c.Call.JSON(ctx, jsonVersion, targetOf+operation, in, out)
}

// Token is the idempotency token of the first version of a secret: a UUID-shaped digest of its id, the same on every
// retry, so a retried create makes one secret.
func Token(id string) string {
	sum := sha256.Sum256([]byte("baori first version " + id))
	text := hex.EncodeToString(sum[:16])
	return text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32]
}

type tag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

// Create creates the secret with its first value and tags, and leaves a secret already there as it is, so a retried
// or repeated attach never replaces a value. It gives the secret's ARN.
func (c Client) Create(ctx context.Context, id, value string, tags map[string]string) (string, error) {
	list := make([]tag, 0, len(tags))
	for key, held := range tags {
		list = append(list, tag{Key: key, Value: held})
	}
	var created struct {
		ARN string `json:"ARN"`
	}
	err := c.do(ctx, "CreateSecret", map[string]any{
		"Name": id, "SecretString": value, "ClientRequestToken": Token(id), "Tags": list,
	}, &created)
	if err == nil {
		return created.ARN, nil
	}
	if !call.Is(err, exists) {
		return "", err
	}
	return c.ARN(ctx, id)
}

// ARN reads a secret's ARN, which carries a suffix AWS chose.
func (c Client) ARN(ctx context.Context, id string) (string, error) {
	var described struct {
		ARN string `json:"ARN"`
	}
	err := c.do(ctx, "DescribeSecret", map[string]string{"SecretId": id}, &described)
	return described.ARN, err
}

// MemoryKey makes a new memory key: 32 random bytes as 64 hex digits, the form the guard reads.
func MemoryKey() (string, error) {
	key := make([]byte, keyBytes)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("making the memory key: %w", err)
	}
	return hex.EncodeToString(key), nil
}

// MemoryKeyID is the id of an environment's memory key under its secrets path.
func MemoryKeyID(path string) string {
	return path + "/" + memory.KeyEnv
}

// Source reads the secrets under one path of Secrets Manager by name.
type Source struct {
	Client Client
	Path   string
}

var _ guardsecrets.Source = Source{}

// Where names the secret, never its value.
func (s Source) Where(name string) string {
	return "the Secrets Manager secret " + s.Path + "/" + name
}

// Read gives a secret's value; a secret not there is not held, and one that cannot be read fails without its value.
func (s Source) Read(name string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	var got struct {
		SecretString string `json:"SecretString"`
	}
	err := s.Client.do(ctx, "GetSecretValue", map[string]string{"SecretId": s.Path + "/" + name}, &got)
	if call.Is(err, notFound) {
		return "", false, nil
	}
	if err != nil {
		return "", true, fmt.Errorf("%s cannot be read: %w", s.Where(name), err)
	}
	if got.SecretString == "" {
		return "", true, fmt.Errorf("%s is empty", s.Where(name))
	}
	return got.SecretString, true, nil
}
