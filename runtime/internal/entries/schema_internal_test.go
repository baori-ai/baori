package entries

import (
	"errors"
	"testing"
)

func TestASchemaThatDoesNotCompileRoutesNothing(t *testing.T) {
	held := contractSchema
	contractSchema = []byte("{")
	defer func() { contractSchema = held }()
	if _, err := Parse([]byte(`{"entries":1,"routes":[]}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}

func TestACountPastTheGoIntegerIsRefused(t *testing.T) {
	data := `{"entries":1,"routes":[{"kind":"http","address":"/a","agent":"a","file":"entries/a.ts",` +
		`"auth":{"kind":"api-key"},"public":false,"rateLimit":{"count":1e30,"per":"min"}}]}`
	if _, err := Parse([]byte(data)); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}
