package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

func TestAURLTheGuardCannotReadIsRefusedNamingOnlyTheConnection(t *testing.T) {
	address := "postgres://ann:secret@db.example:port/shop"
	_, err := postgres.Open(context.Background(), connection, address, postgres.DefaultPool())
	if err == nil || !strings.Contains(err.Error(), connection) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("an unreadable url gave %v", err)
	}
}

func TestAServerThatDoesNotAnswerIsUnreachableAndDoctorSaysSo(t *testing.T) {
	address := "postgres://ann@127.0.0.1:1/shop?sslmode=disable&connect_timeout=1"
	_, _, err := postgres.Version(context.Background(), connection, address)
	if !errors.Is(err, postgres.ErrUnreachable) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("a server that does not answer gave %v", err)
	}
}
