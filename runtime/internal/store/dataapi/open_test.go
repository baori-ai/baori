package dataapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// migratedAPI is a Data API server that reports the schema already at the current version, so Open runs no step and
// opens the store over the reused Postgres dialect. It searches by words, since it serves no vector extension.
func migratedAPI(current int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathBegin:
			_, _ = w.Write([]byte(`{"transactionId":"tx-1"}`))
		case pathCommit, pathRollback:
			_, _ = w.Write([]byte(`{}`))
		default:
			var req executeRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			writeMigration(w, req.Sql, current)
		}
	})
}

func writeMigration(w http.ResponseWriter, sql string, current int) {
	if strings.Contains(sql, "COALESCE(MAX(version)") {
		version := int64(current)
		out := executeResult{
			ColumnMetadata: []columnMeta{{Name: "version"}},
			Records:        [][]field{{{LongValue: &version}}},
		}
		data, _ := json.Marshal(out)
		_, _ = w.Write(data)
		return
	}
	_, _ = w.Write([]byte(`{"numberOfRecordsUpdated":0}`))
}

func TestAC2OpenMigratesOverTheReusedPostgresDialectAndNamesTheConnection(t *testing.T) {
	current := len(postgres.Dialect().Steps)
	server := httptest.NewServer(migratedAPI(current))
	t.Cleanup(server.Close)
	store, err := Open(context.Background(), "aurora-runs", Config{
		Endpoint: server.URL, Region: "eu-west-1", ResourceARN: "arn:cluster", SecretARN: "arn:secret",
		Database: "runs", Clock: &fakeClock{now: time.Unix(1, 0)}, Client: server.Client(),
		Env: func(string) string { return "" },
	})
	if err != nil {
		t.Fatalf("Open gave %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if store.Connection() != "aurora-runs" {
		t.Fatalf("the store was opened under %q", store.Connection())
	}
	if got := store.Current(); got != current {
		t.Fatalf("the store runs %d schema steps, not the Postgres dialect's %d", got, current)
	}
}

func TestAC2OpenOnAnUnreachableClusterIsNamedByConnectionAlone(t *testing.T) {
	_, err := Open(context.Background(), "aurora-runs", Config{
		Endpoint: "http://127.0.0.1:1", Region: "eu-west-1", ResourceARN: "arn:cluster", SecretARN: "arn:secret",
		Database: "runs", Client: &http.Client{Timeout: time.Second}, Env: func(string) string { return "" },
	})
	if !errors.Is(err, ErrUnreachable) || !strings.Contains(err.Error(), "aurora-runs") {
		t.Fatalf("an unreachable cluster gave %v", err)
	}
	if strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "arn:secret") {
		t.Fatalf("the error leaked the endpoint or the secret: %v", err)
	}
}
