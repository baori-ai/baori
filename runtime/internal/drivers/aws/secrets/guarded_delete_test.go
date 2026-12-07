package secrets_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
)

const (
	memoryRef   = "baori/baori-acme-production-1/BAORI_MEMORY_KEY"
	clusterName = "baori-acme-production-1-run"
	// heldKeyPart repeated is a fake memory key, built so no line holds a secret-looking value.
	heldKeyPart = "6b"
	opCreate    = "CreateSecret"
	opDescribe  = "DescribeSecret"
	opRestore   = "RestoreSecret"
)

// vault is a Secrets Manager fake that records every call and the body of each delete.
type vault struct {
	mu      sync.Mutex
	values  map[string]string
	calls   []string
	deletes []map[string]any
	bodies  []string
	deleted map[string]bool
}

func (v *vault) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var in map[string]any
	_ = json.Unmarshal(body, &in)
	v.mu.Lock()
	defer v.mu.Unlock()
	operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "secretsmanager.")
	v.calls = append(v.calls, operation)
	if operation != opCreate {
		v.bodies = append(v.bodies, string(body))
	}
	switch operation {
	case opDescribe:
		if _, there := v.values[in["SecretId"].(string)]; !there {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"ResourceNotFoundException"}`))
			return
		}
		if v.deleted[in["SecretId"].(string)] {
			_, _ = w.Write([]byte(`{"ARN":"arn:aws:secretsmanager:eu-west-1:123456789012:secret:x","DeletedDate":1.7e9}`))
			return
		}
		_, _ = w.Write([]byte(`{"ARN":"arn:aws:secretsmanager:eu-west-1:123456789012:secret:x"}`))
	case opRestore:
		delete(v.deleted, in["SecretId"].(string))
		_, _ = w.Write([]byte(`{"ARN":"arn:aws:secretsmanager:eu-west-1:123456789012:secret:x"}`))
	case opCreate:
		v.values[in["Name"].(string)] = in["SecretString"].(string)
		_, _ = w.Write([]byte(`{"ARN":"arn:aws:secretsmanager:eu-west-1:123456789012:secret:x"}`))
	case "DeleteSecret":
		v.deletes = append(v.deletes, in)
		v.deleted[in["SecretId"].(string)] = true
		_, _ = w.Write([]byte(`{}`))
	}
}

func signed(endpoint, service string) *call.Client {
	return &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: endpoint}, Host: service, Service: service,
		Credentials: func(string) string { return "x" },
	}
}

func newVault(t *testing.T) (*vault, secrets.Client) {
	t.Helper()
	fake := &vault{values: map[string]string{}, deleted: map[string]bool{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, secrets.Client{Call: signed(server.URL, secrets.Service)}
}

// runDatabase is an RDS fake that holds one cluster in the given status, or none when it is empty.
func runDatabase(t *testing.T, status string) secrets.RunDatabase {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if status == "" || form.Get("Action") != "DescribeDBClusters" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`<ErrorResponse><Error><Code>DBClusterNotFoundFault</Code></Error></ErrorResponse>`))
			return
		}
		_, _ = w.Write([]byte(`<DescribeDBClustersResponse><DescribeDBClustersResult><DBClusters><DBCluster>` +
			`<DBClusterIdentifier>` + clusterName + `</DBClusterIdentifier><Status>` + status + `</Status>` +
			`</DBCluster></DBClusters></DescribeDBClustersResult></DescribeDBClustersResponse>`))
	}))
	t.Cleanup(server.Close)
	database := rds.Client{Call: signed(server.URL, rds.Service)}
	return func(ctx context.Context) (bool, error) { return database.Exists(ctx, clusterName) }
}

// @obligation AC-32
// TestAC32TheMemoryKeyDeleteIsRefusedWhileTheRunDatabaseExists proves F7: while the environment's run database exists,
// in any state, deleting among them, or when that cannot be told, the delete is refused and nothing is sent.
func TestAC32TheMemoryKeyDeleteIsRefusedWhileTheRunDatabaseExists(t *testing.T) {
	for _, status := range []string{"available", "creating", rds.StatusDeleting, "stopped"} {
		fake, client := newVault(t)
		err := client.DeleteMemoryKey(t.Context(), memoryRef, 0, runDatabase(t, status))
		if !errors.Is(err, secrets.ErrRunDatabase) || len(fake.calls) != 0 {
			t.Fatalf("AC-32 a %s run database let the delete through: %v after %v", status, err, fake.calls)
		}
	}
	fake, client := newVault(t)
	unknown := func(context.Context) (bool, error) { return false, errors.New("RDS cannot be reached") }
	for _, database := range []secrets.RunDatabase{unknown, nil} {
		if err := client.DeleteMemoryKey(t.Context(), memoryRef, 0, database); !errors.Is(err, secrets.ErrRunDatabase) {
			t.Fatalf("AC-32 a run database that cannot be told let the delete through: %v", err)
		}
	}
	if len(fake.calls) != 0 {
		t.Fatalf("AC-32 a refused delete sent %v", fake.calls)
	}
}

// @obligation AC-32
// TestAC32AnAllowedDeleteKeepsARecoveryWindowAndNeverForces proves a delete once the run database is gone keeps a
// recovery window of 30 days unless 7 to 30 is asked, never sends ForceDeleteWithoutRecovery, and refuses any other
// window before anything is sent.
func TestAC32AnAllowedDeleteKeepsARecoveryWindowAndNeverForces(t *testing.T) {
	fake, client := newVault(t)
	gone := runDatabase(t, "")
	for _, days := range []int{0, secrets.MinRecoveryDays, secrets.MaxRecoveryDays} {
		if err := client.DeleteMemoryKey(t.Context(), memoryRef, days, gone); err != nil {
			t.Fatalf("AC-32 an allowed delete of %d days failed: %v", days, err)
		}
	}
	for at, want := range []float64{30, 7, 30} {
		sent := fake.deletes[at]
		if sent["RecoveryWindowInDays"] != want || sent["SecretId"] != memoryRef {
			t.Fatalf("AC-32 delete %d sent %v, want %v days", at, sent, want)
		}
		if _, forced := sent["ForceDeleteWithoutRecovery"]; forced {
			t.Fatalf("AC-32 delete %d forced: %v", at, sent)
		}
	}
	for _, days := range []int{-1, 6, 31} {
		err := client.DeleteMemoryKey(t.Context(), memoryRef, days, gone)
		if !errors.Is(err, secrets.ErrRecoveryWindow) || len(fake.deletes) != 3 {
			t.Fatalf("AC-32 a %d day window was not refused: %v", days, err)
		}
	}
}

// @obligation AC-31
// TestAC31TheMemoryKeyIsMadeInsideTheGateAndNeverGivenBack proves the key is made only when no secret is there, sent
// only in CreateSecret, never in any other call or in an error, even when the make fails with the key in its text.
func TestAC31TheMemoryKeyIsMadeInsideTheGateAndNeverGivenBack(t *testing.T) {
	fake, client := newVault(t)
	key := strings.Repeat(heldKeyPart, 32)
	made := 0
	generate := func() (string, error) { made++; return key, nil }
	if err := client.EnsureMemoryKey(t.Context(), memoryRef, generate, map[string]string{"a": "b"}); err != nil {
		t.Fatalf("AC-31 making the key: %v", err)
	}
	if fake.values[memoryRef] != key || made != 1 {
		t.Fatalf("AC-31 the key was made %d times and stored as %d bytes", made, len(fake.values[memoryRef]))
	}
	for _, body := range fake.bodies {
		if strings.Contains(body, key) {
			t.Fatalf("AC-31 the key left in %s", body)
		}
	}
	_, other := newVault(t)
	err := other.EnsureMemoryKey(t.Context(), memoryRef, func() (string, error) {
		return "", errors.New("no entropy for " + key)
	}, nil)
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("AC-31 a failed make gave %v", err)
	}
	refused := secrets.Client{Call: signed("http://127.0.0.1:1", secrets.Service)}
	refused.Call.Retry = call.Retry{Attempts: 1}
	err = refused.EnsureMemoryKey(t.Context(), memoryRef, generate, nil)
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("AC-31 an unreached service gave %v", err)
	}
}

// @obligation AC-34
// TestAC34ARerunNeverReplacesOrResendsTheMemoryKey proves a key already there is neither made again, read nor sent.
func TestAC34ARerunNeverReplacesOrResendsTheMemoryKey(t *testing.T) {
	fake, client := newVault(t)
	kept := strings.Repeat(heldKeyPart, 32)
	fake.values[memoryRef] = kept
	generate := func() (string, error) { t.Fatal("AC-34 a new key was made"); return "", nil }
	for range 2 {
		if err := client.EnsureMemoryKey(t.Context(), memoryRef, generate, nil); err != nil {
			t.Fatalf("AC-34 a re-run failed: %v", err)
		}
	}
	if fake.values[memoryRef] != kept || strings.Join(fake.calls, ",") != opDescribe+","+opDescribe {
		t.Fatalf("AC-34 a re-run sent %v", fake.calls)
	}
}

// @obligation AC-32
// @obligation AC-34
// TestAC34AReattachRestoresAMemoryKeyScheduledForDeletion proves a re-attach inside the recovery window restores the
// key it keeps, so AWS never deletes it later, makes no new key and never sends the key; a restore that fails stops
// the attach without the key in its error.
func TestAC34AReattachRestoresAMemoryKeyScheduledForDeletion(t *testing.T) {
	fake, client := newVault(t)
	kept := strings.Repeat(heldKeyPart, 32)
	fake.values[memoryRef] = kept
	if err := client.DeleteMemoryKey(t.Context(), memoryRef, 0, runDatabase(t, "")); err != nil {
		t.Fatalf("AC-34 the delete failed: %v", err)
	}
	generate := func() (string, error) { t.Fatal("AC-34 a new key was made"); return "", nil }
	if err := client.EnsureMemoryKey(t.Context(), memoryRef, generate, nil); err != nil {
		t.Fatalf("AC-34 the re-attach failed: %v", err)
	}
	want := "DeleteSecret," + opDescribe + "," + opRestore
	if got := strings.Join(fake.calls, ","); got != want || fake.deleted[memoryRef] || fake.values[memoryRef] != kept {
		t.Fatalf("AC-34 the re-attach sent %s, want %s", got, want)
	}
	for _, body := range fake.bodies {
		if strings.Contains(body, kept) {
			t.Fatalf("AC-31 the key left in %s", body)
		}
	}
	if err := client.EnsureMemoryKey(t.Context(), memoryRef, generate, nil); err != nil ||
		fake.calls[len(fake.calls)-1] != opDescribe {
		t.Fatalf("AC-34 a restored key was restored again: %v after %v", err, fake.calls)
	}
}

// @obligation AC-34
// TestAC34ARestoreThatFailsStopsTheAttach proves a memory key scheduled for deletion that cannot be restored stops the
// attach with a plain error, and no new key is made.
func TestAC34ARestoreThatFailsStopsTheAttach(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.Header.Get("X-Amz-Target"), opRestore) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"InvalidRequestException"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ARN":"arn:x","DeletedDate":1.7e9}`))
	}))
	t.Cleanup(server.Close)
	client := secrets.Client{Call: signed(server.URL, secrets.Service)}
	client.Call.Retry = call.Retry{Attempts: 1}
	generate := func() (string, error) { t.Fatal("AC-34 a new key was made"); return "", nil }
	err := client.EnsureMemoryKey(t.Context(), memoryRef, generate, nil)
	if err == nil || !strings.Contains(err.Error(), "scheduled for deletion") {
		t.Fatalf("AC-34 a failed restore gave %v", err)
	}
}
