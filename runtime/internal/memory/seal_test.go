package memory_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

const email = "email"

func sealer(t *testing.T, key []byte) *memory.Sealer {
	t.Helper()
	s, err := memory.NewSealer(key, rand.Reader)
	if err != nil {
		t.Fatalf("making a sealer: %v", err)
	}
	return s
}

func sessionKey(t *testing.T) []byte {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatalf("making a session key: %v", err)
	}
	return key
}

func personalBody() wire.Body {
	return wire.Body{Fields: map[string]any{email: "ann@example.com", lastTopic: refund}}
}

func TestMemoryRuleCAPersonalFieldIsSealedBeforeTheDriverAndOpensAgain(t *testing.T) {
	s := sealer(t, sessionKey(t))
	key := memory.KeyOf(notes, customer, "abc")
	sealed, err := s.Seal(personalBody(), key, map[string]bool{email: true})
	if err != nil {
		t.Fatalf("sealing: %v", err)
	}
	data, _ := json.Marshal(sealed)
	if bytes.Contains(data, []byte("ann@example.com")) || sealed.Fields[lastTopic] != refund ||
		!reflect.DeepEqual(sealed.Envelope.Sealed, []string{email}) {
		t.Fatalf("the driver would see %s", data)
	}
	opened, err := s.Open(sealed, key)
	if err != nil || !reflect.DeepEqual(opened.Fields, personalBody().Fields) || opened.Envelope.Sealed != nil {
		t.Fatalf("opened %v, %v", opened.Fields, err)
	}
}

func TestMemoryRuleCAChangedKeyOrAMovedValueFailsAndNamesOnlyTheDigest(t *testing.T) {
	key := memory.KeyOf(notes, customer, "abc")
	sealed, _ := sealer(t, sessionKey(t)).Seal(personalBody(), key, map[string]bool{email: true})
	_, err := sealer(t, sessionKey(t)).Open(sealed, key)
	if !errors.Is(err, memory.ErrKey) || !strings.Contains(err.Error(), "the key changed since it was written, so "+
		"the record is kept") || strings.Contains(err.Error(), "ann@") {
		t.Fatalf("got %v", err)
	}
	same := sealer(t, sessionKey(t))
	sealed, _ = same.Seal(personalBody(), key, map[string]bool{email: true})
	if _, err := same.Open(sealed, memory.KeyOf(notes, customer, "other")); !errors.Is(err, memory.ErrKey) {
		t.Fatalf("a value moved to another subject opened: %v", err)
	}
	sealed.Fields[email] = "not sealed"
	if _, err := same.Open(sealed, key); !errors.Is(err, memory.ErrKey) {
		t.Fatalf("plain text opened: %v", err)
	}
}

func TestMemoryRuleCAValueThatCannotBeSealedOrANonceThatCannotBeReadFails(t *testing.T) {
	key := memory.KeyOf(notes, customer, "abc")
	body := wire.Body{Fields: map[string]any{email: make(chan int)}}
	if _, err := sealer(t, sessionKey(t)).Seal(body, key, map[string]bool{email: true}); err == nil {
		t.Fatal("a value that cannot be written was sealed")
	}
	broken, _ := memory.NewSealer(sessionKey(t), iotest.ErrReader(errors.New("no randomness")))
	if _, err := broken.Seal(personalBody(), key, map[string]bool{email: true}); err == nil {
		t.Fatal("sealed with no nonce")
	}
	if _, err := memory.SessionKey(iotest.ErrReader(errors.New("no randomness"))); !errors.Is(err, memory.ErrKey) {
		t.Fatalf("got %v", err)
	}
	for _, key := range [][]byte{nil, make([]byte, 16)} {
		if _, err := memory.NewSealer(key, rand.Reader); !errors.Is(err, memory.ErrKey) {
			t.Fatalf("a key of %d bytes gave %v", len(key), err)
		}
	}
}

func TestMemoryRuleCTheLiveKeyIsReadFromItsVariableAsHexOrBase64(t *testing.T) {
	raw := bytes.Repeat([]byte{7}, 32)
	for _, text := range []string{hex.EncodeToString(raw), base64.StdEncoding.EncodeToString(raw)} {
		got, err := memory.LiveKey(func(name string) string {
			if name != memory.KeyEnv {
				return ""
			}
			return text
		})
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("%q gave %v, %v", text, got, err)
		}
	}
	for text, want := range map[string]string{"": "is not set: set BAORI_MEMORY_KEY", "abcd": "is not 32 bytes"} {
		_, err := memory.LiveKey(func(string) string { return text })
		if !errors.Is(err, memory.ErrKey) || !strings.Contains(err.Error(), want) {
			t.Fatalf("%q gave %v", text, err)
		}
	}
}
