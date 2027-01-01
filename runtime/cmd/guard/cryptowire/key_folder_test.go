package cryptowire

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
)

// oneAccount is the Secrets Manager of one account and region, which every environment there shares.
type oneAccount struct {
	mu   sync.Mutex
	held map[string][]byte
}

func (a *oneAccount) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var in struct {
		Name         string `json:"Name"`
		SecretID     string `json:"SecretId"`
		SecretBinary []byte `json:"SecretBinary"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	_, operation, _ := strings.Cut(r.Header.Get("X-Amz-Target"), ".")
	name := in.Name + in.SecretID
	kept, there := a.held[name]
	refuse := func(code string) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"__type": code})
	}
	switch {
	case operation == "CreateSecret" && there:
		refuse("ResourceExistsException")
	case operation == "CreateSecret":
		a.held[name] = in.SecretBinary
		_, _ = w.Write([]byte("{}"))
	case operation == "GetSecretValue" && !there:
		refuse("ResourceNotFoundException")
	case operation == "GetSecretValue":
		_ = json.NewEncoder(w).Encode(map[string]any{"SecretBinary": kept})
	case operation == "ListSecrets":
		listed := []map[string]any{}
		for one := range a.held {
			listed = append(listed, map[string]any{"Name": one})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"SecretList": listed})
	default:
		_, _ = w.Write([]byte("{}"))
	}
}

// secretsAt is a client of the Secrets Manager at an address.
func secretsAt(address string) *call.Client {
	const service = "secretsmanager"
	return &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: address}, Host: service, Service: service,
		Retry: call.Retry{Attempts: 1},
	}
}

// @obligation AC-30
// TestAC30EnvironmentsOfOneAccountKeepTheirServerKeysApart starts the guards of one account and region: one of before
// a function was told its key folder, one whose owner named its environment by hand, and two that are told, one of them
// with a name for its calls between agents as well. Each keeps its own memory key and starts again on it, the older
// ones where they stored it. A second older one is refused, as it finds the key of the first.
func TestAC30EnvironmentsOfOneAccountKeepTheirServerKeysApart(t *testing.T) {
	account := &oneAccount{held: map[string][]byte{}}
	server := httptest.NewServer(account)
	t.Cleanup(server.Close)
	start := func(folder, environment, key string) error {
		_, err := Start(t.Context(), Config{
			StateDir: t.TempDir(),
			Env: envOf(map[string]string{
				TargetSetting: awsTarget, KeysPathSetting: folder, EnvironmentSetting: environment,
				memory.KeyEnv: strings.Repeat(key, 32),
			}),
			AWS: secretsAt(server.URL),
		})
		return err
	}
	for range 2 {
		for key, told := range map[string][2]string{
			"01": {},
			"02": {"", "by-hand"},
			"03": {"baori/keys/baori-acme-staging"},
			"04": {"baori/keys/baori-acme-live", "live"},
		} {
			if err := start(told[0], told[1], key); err != nil {
				t.Fatalf("AC-30 the guard told %q did not start: %v", told, err)
			}
		}
	}
	names := []string{}
	for name := range account.held {
		names = append(names, name)
	}
	slices.Sort(names)
	if want := []string{
		"baori/keys/baori-acme-live/s1@env-live", "baori/keys/baori-acme-staging/s1@env-live",
		"baori/keys/by-hand/s1@env-live", "baori/keys/s1@env-live",
	}; !slices.Equal(names, want) {
		t.Fatalf("AC-30 the keys are at %v, want %v", names, want)
	}
	if err := start("", "", "05"); !errors.Is(err, envimport.ErrDifferent) || !errors.Is(err, ErrRefused) {
		t.Fatalf("AC-30 a second environment in the shared folder gave %v", err)
	}
}

// @obligation AC-30
// TestAC30AGuardWhoseKeyFolderLacksAKeyOfItsDataDoesNotStart is an older environment that was removed and attached
// again: its function has a new, empty key folder, while its data is sealed under a key made since its first start. It
// says which key is missing, where, and what to do. With the key copied there, or with no data yet, it starts.
func TestAC30AGuardWhoseKeyFolderLacksAKeyOfItsDataDoesNotStart(t *testing.T) {
	account := &oneAccount{held: map[string][]byte{}}
	server := httptest.NewServer(account)
	t.Cleanup(server.Close)
	w := started(t, Config{
		StateDir: t.TempDir(),
		Env: envOf(map[string]string{
			TargetSetting: awsTarget, KeysPathSetting: "baori/keys/baori-acme-live", memory.KeyEnv: strings.Repeat("01", 32),
		}),
		AWS: secretsAt(server.URL),
	})
	d := fake.New()
	if err := w.Verify(t.Context(), d); err != nil {
		t.Fatalf("AC-30 a new environment with no data gave %v", err)
	}
	sealedUnder(t, d, "legacy", "s1:env-live", "s1:later")
	err := w.Verify(t.Context(), d)
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("AC-30 a key folder that lacks a key of its data gave %v", err)
	}
	for _, said := range []string{"no key s1:later under baori/keys/baori-acme-live/", "copy"} {
		if !strings.Contains(err.Error(), said) {
			t.Errorf("AC-30 the refusal does not say %q: %v", said, err)
		}
	}
	account.mu.Lock()
	account.held["baori/keys/baori-acme-live/s1@later"] = []byte("{}")
	account.mu.Unlock()
	if err := w.Verify(t.Context(), d); err != nil {
		t.Fatalf("AC-30 with the key copied to its folder the guard gave %v", err)
	}
	server.Close()
	if err := w.Verify(t.Context(), d); !errors.Is(err, ErrRefused) || strings.Contains(err.Error(), "copy") {
		t.Fatalf("AC-30 a key store that cannot be read gave %v", err)
	}
}
