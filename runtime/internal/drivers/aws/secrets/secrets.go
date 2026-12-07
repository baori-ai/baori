// Package secrets is the secrets path of an environment in AWS Secrets Manager: it creates the memory key once with an
// idempotency token so a retried create makes one secret and never replaces a key, and reads secrets by name as a
// secrets.Source, so the guard's one reader finds them before the environment. A memory key is deleted only with a
// recovery window and never while the environment's run database exists (F7). No value is ever put in an error.
package secrets

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	// fieldSecretID names the secret a call reads, describes or deletes.
	fieldSecretID = "SecretId"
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
	err := c.do(ctx, "DescribeSecret", map[string]string{fieldSecretID: id}, &described)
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

// EnsureMemoryKey makes the memory key at id when no secret is there, calling generate inside this process only then,
// and writes it straight to Secrets Manager. It never gives the key or its ARN back, and a key already there is never
// read, sent or replaced, so a re-run attach keeps it. A key scheduled for deletion is restored first, so AWS does not
// delete it once its recovery window ends (F7).
func (c Client) EnsureMemoryKey(ctx context.Context, id string, generate func() (string, error),
	tags map[string]string,
) error {
	deleting, err := c.scheduled(ctx, id)
	switch {
	case err == nil && deleting:
		return c.restore(ctx, id)
	case err == nil || !call.Is(err, notFound):
		return err
	}
	key, err := generate()
	if err != nil {
		return errors.New("the memory key could not be made")
	}
	_, err = c.Create(ctx, id, key, tags)
	return err
}

// scheduled tells whether the secret at id is scheduled for deletion: DescribeSecret gives a DeletedDate only then.
// https://docs.aws.amazon.com/secretsmanager/latest/apireference/API_DescribeSecret.html
func (c Client) scheduled(ctx context.Context, id string) (bool, error) {
	var described struct {
		DeletedDate json.RawMessage `json:"DeletedDate"`
	}
	if err := c.do(ctx, "DescribeSecret", map[string]string{fieldSecretID: id}, &described); err != nil {
		return false, err
	}
	return len(described.DeletedDate) > 0 && string(described.DeletedDate) != "null", nil
}

// restore cancels the scheduled deletion of the secret at id, which keeps its value.
// https://docs.aws.amazon.com/secretsmanager/latest/apireference/API_RestoreSecret.html
func (c Client) restore(ctx context.Context, id string) error {
	if err := c.do(ctx, "RestoreSecret", map[string]string{fieldSecretID: id}, nil); err != nil {
		return fmt.Errorf("the memory key is scheduled for deletion and could not be restored: %w", err)
	}
	return nil
}

// The recovery window a memory key delete keeps, in days, as DeleteSecret allows it.
// https://docs.aws.amazon.com/secretsmanager/latest/apireference/API_DeleteSecret.html
const (
	MinRecoveryDays     = 7
	MaxRecoveryDays     = 30
	DefaultRecoveryDays = 30
)

// ErrRunDatabase refuses the delete of a memory key while the environment's run database exists (F7): the key is
// what reads the memory the database holds.
var ErrRunDatabase = errors.New("the memory key is kept while the environment's run database exists")

// ErrRecoveryWindow refuses a recovery window outside 7 to 30 days.
var ErrRecoveryWindow = errors.New("the memory key delete needs a recovery window of 7 to 30 days")

// RunDatabase says whether an environment's run database exists in any state, deleting among them.
type RunDatabase func(ctx context.Context) (bool, error)

// DeleteMemoryKey schedules the delete of the memory key at id with a recovery window, never
// ForceDeleteWithoutRecovery, so it can be restored within the window. Zero days is DefaultRecoveryDays. It asks the
// run database first and refuses while it exists, or when that cannot be told.
func (c Client) DeleteMemoryKey(ctx context.Context, id string, days int, database RunDatabase) error {
	if days == 0 {
		days = DefaultRecoveryDays
	}
	if days < MinRecoveryDays || days > MaxRecoveryDays {
		return fmt.Errorf("%w, not %d", ErrRecoveryWindow, days)
	}
	if database == nil {
		return fmt.Errorf("%w: no run database was asked", ErrRunDatabase)
	}
	exists, err := database(ctx)
	if err != nil {
		return fmt.Errorf("%w: whether it exists cannot be told: %w", ErrRunDatabase, err)
	}
	if exists {
		return fmt.Errorf("%w: delete the run database first", ErrRunDatabase)
	}
	return c.do(ctx, "DeleteSecret", map[string]any{fieldSecretID: id, "RecoveryWindowInDays": days}, nil)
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
	err := s.Client.do(ctx, "GetSecretValue", map[string]string{fieldSecretID: s.Path + "/" + name}, &got)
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
