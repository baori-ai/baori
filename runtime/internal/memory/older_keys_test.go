package memory_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
)

func hexKey(fill byte) string { return hex.EncodeToString(bytes.Repeat([]byte{fill}, 32)) }

// @obligation AC-35
// @obligation LW-14
func TestAC35OlderKeysReadsAListAndTreatsUnsetOrEmptyAsNone(t *testing.T) {
	for _, value := range []string{"", "   "} {
		keys, err := memory.OlderKeys(func(string) string { return value })
		if keys != nil || err != nil {
			t.Fatalf("%q gave %v (%v), want none", value, keys, err)
		}
	}
	list := hexKey(1) + " , " + hexKey(2)
	keys, err := memory.OlderKeys(func(name string) string {
		if name != memory.OlderKeysEnv {
			t.Errorf("read %q, want only %s", name, memory.OlderKeysEnv)
		}
		return list
	})
	if err != nil || len(keys) != 2 || !bytes.Equal(keys[1], bytes.Repeat([]byte{2}, 32)) {
		t.Fatalf("got %v (%v), want two keys", keys, err)
	}
}

// @obligation AC-35
// @obligation LW-14
func TestAC35OlderKeysRefusesABadEntryOrALongListWithoutPrintingTheValue(t *testing.T) {
	secret := "not-a-key-but-looking-like-one" //nolint:gosec // a synthetic value, never a credential
	_, err := memory.OlderKeys(func(string) string { return hexKey(1) + "," + secret })
	if !errors.Is(err, memory.ErrKey) || !strings.Contains(err.Error(), "entry 2") ||
		!strings.Contains(err.Error(), memory.OlderKeysEnv) || strings.Contains(err.Error(), secret) {
		t.Fatalf("got %v, want a refusal naming the list and entry 2, never the value", err)
	}
	long := strings.TrimSuffix(strings.Repeat(hexKey(1)+",", memory.MaxOlderKeys+1), ",")
	if _, err := memory.OlderKeys(func(string) string { return long }); !errors.Is(err, memory.ErrKey) {
		t.Fatalf("got %v, want a refusal for a list over the limit", err)
	}
}
