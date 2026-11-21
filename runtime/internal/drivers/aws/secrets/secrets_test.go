package secrets_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
)

type fakeSecrets struct {
	values map[string]string
	tokens map[string]string
	fail   string
}

func (f *fakeSecrets) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "secretsmanager.")
	if operation == f.fail {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"__type":"AccessDeniedException"}`))
		return
	}
	switch operation {
	case "CreateSecret":
		name := in["Name"].(string)
		if _, found := f.values[name]; found {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"ResourceExistsException"}`))
			return
		}
		f.values[name], f.tokens[name] = in["SecretString"].(string), in["ClientRequestToken"].(string)
		_, _ = w.Write([]byte(`{"ARN":"arn:secret:` + name + `"}`))
	case "DescribeSecret":
		_, _ = w.Write([]byte(`{"ARN":"arn:secret:` + in["SecretId"].(string) + `"}`))
	default:
		value, found := f.values[in["SecretId"].(string)]
		if !found {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"ResourceNotFoundException"}`))
			return
		}
		body, _ := json.Marshal(map[string]string{"SecretString": value})
		_, _ = w.Write(body)
	}
}

func client(t *testing.T) (*fakeSecrets, secrets.Client) {
	t.Helper()
	fake := &fakeSecrets{values: map[string]string{}, tokens: map[string]string{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, secrets.Client{Call: &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL},
		Host:     secrets.Service, Service: secrets.Service, Retry: call.Retry{Attempts: 1},
	}}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestTheMemoryKeyIsCreatedOnceAndNeverReplaced(t *testing.T) {
	fake, c := client(t)
	key, err := secrets.MemoryKey()
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(key) {
		t.Fatalf("the memory key is %d characters, %v", len(key), err)
	}
	id := secrets.MemoryKeyID("baori/env1")
	if id != "baori/env1/BAORI_MEMORY_KEY" {
		t.Fatalf("the memory key id is %q", id)
	}
	for _, value := range []string{key, "another"} {
		arn, err := c.Create(context.Background(), id, value, map[string]string{"baori:managed": "true"})
		if err != nil || arn != "arn:secret:"+id {
			t.Fatalf("creating the key gave %q %v", arn, err)
		}
	}
	if fake.values[id] != key || fake.tokens[id] != secrets.Token(id) || secrets.Token(id) == secrets.Token("x") {
		t.Fatal("a repeated create replaced the key or sent another token")
	}
	for _, failing := range []string{"CreateSecret", "DescribeSecret"} {
		fake.fail = failing
		if _, err := c.Create(context.Background(), id, key, nil); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestTheSourceReadsByNameAndNeverShowsAValue(t *testing.T) {
	fake, c := client(t)
	fake.values["baori/env1/BAORI_MEMORY_KEY"] = "s3cr3t-value"
	fake.values["baori/env1/EMPTY"] = ""
	source := secrets.Source{Client: c, Path: "baori/env1"}
	if value, held, err := source.Read("BAORI_MEMORY_KEY"); err != nil || !held || value != "s3cr3t-value" {
		t.Fatalf("the read gave %v %v", held, err)
	}
	if _, held, err := source.Read("MISSING"); held || err != nil {
		t.Fatalf("a missing secret gave %v %v", held, err)
	}
	if _, held, err := source.Read("EMPTY"); !held || err == nil {
		t.Fatalf("an empty secret gave %v %v", held, err)
	}
	fake.fail = "GetSecretValue"
	_, held, err := source.Read("BAORI_MEMORY_KEY")
	if !held || err == nil || strings.Contains(err.Error(), "s3cr3t") ||
		!strings.Contains(source.Where("X"), "baori/env1/X") {
		t.Fatalf("a refused read gave %v %v", held, err)
	}
}
