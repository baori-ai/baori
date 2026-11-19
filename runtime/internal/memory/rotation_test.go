package memory_test

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
)

// rotatingEnv is the secrets a guard reads, which a test rotates.
type rotatingEnv map[string]string

func (r rotatingEnv) get(name string) string { return r[name] }

// liveRotation reads the current and previous memory keys on each use, as the guard does.
func liveRotation(secrets rotatingEnv) memory.Rotation {
	return func() ([]byte, []byte, error) {
		current, err := memory.LiveKey(secrets.get)
		if err != nil {
			return nil, nil, err
		}
		previous, err := memory.PreviousKey(secrets.get)
		return current, previous, err
	}
}

func TestAC40AFieldSealedUnderTheOldKeyOpensWithThePreviousAndANewOneWithTheCurrentOnly(t *testing.T) {
	old, current := sessionKey(t), sessionKey(t)
	secrets := rotatingEnv{memory.KeyEnv: hex.EncodeToString(old)}
	s, err := memory.NewRotating(liveRotation(secrets), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	context := []byte("bound")
	before, err := s.SealValue("ada@example.com", context)
	if err != nil {
		t.Fatal(err)
	}
	secrets[memory.KeyEnv] = hex.EncodeToString(current)
	if _, err := s.OpenValue(before, context); !errors.Is(err, memory.ErrKey) {
		t.Errorf("with no previous key the old field gave %v", err)
	}
	secrets[memory.PreviousKeyEnv] = hex.EncodeToString(old)
	if opened, err := s.OpenValue(before, context); opened != "ada@example.com" || err != nil {
		t.Errorf("with the previous key the old field gave %v %v", opened, err)
	}
	after, _ := s.SealValue("bo@example.com", context)
	if opened, err := sealer(t, current).OpenValue(after, context); opened != "bo@example.com" || err != nil {
		t.Errorf("a field written after the rotation does not open under the current key: %v", err)
	}
	if _, err := sealer(t, old).OpenValue(after, context); err == nil {
		t.Error("a field written after the rotation opens under the old key")
	}
	brokenKeys(t, s, secrets, before, context)
}

func brokenKeys(t *testing.T, s *memory.Sealer, secrets rotatingEnv, before string, context []byte) {
	t.Helper()
	secrets[memory.PreviousKeyEnv] = "short"
	if _, err := s.SealValue("x", context); err == nil || !strings.Contains(err.Error(), memory.PreviousKeyEnv) {
		t.Errorf("a broken previous key gave %v", err)
	}
	delete(secrets, memory.KeyEnv)
	if _, err := s.OpenValue(before, context); err == nil || !strings.Contains(err.Error(), memory.KeyEnv) {
		t.Errorf("a missing key gave %v", err)
	}
}
