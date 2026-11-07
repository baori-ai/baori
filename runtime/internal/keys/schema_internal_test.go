package keys

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestASchemaThatDoesNotCompileHoldsNoKey(t *testing.T) {
	held := contractSchema
	contractSchema = []byte("{")
	defer func() { contractSchema = held }()
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte(`{"keys":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewStore(path).Lookup("x", time.Now()); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}

func TestAnExpiryGoCannotReadIsRefused(t *testing.T) {
	text := `{"keys":[{"name":"a","hash":"` + Hash("x") +
		`","permissions":["operator"],"expires":"2026-01-01t00:00:00z"}]}`
	if _, err := parse([]byte(text)); err == nil {
		t.Skip("this Go reads a lowercase date-time")
	}
}
