package export

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
)

type logged struct {
	event, who string
	ids        []cryptojob.KeyID
}

type fixture struct {
	store    keystore.Store
	material map[cryptojob.KeyID][]byte
	logs     []logged
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{store: keystore.Open(keystore.Memory()), material: map[cryptojob.KeyID][]byte{}}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i, e := range []keystore.Entry{
		{ID: "s1:export-memory", Algorithm: "aes-256-gcm", Purpose: keystore.PurposeMemorySeal, Generation: "g1"},
		{ID: "s1:export-link", Algorithm: "aes-256-gcm", Purpose: keystore.PurposeLinkSeal, Generation: "g1"},
	} {
		e.ValidFrom, e.AnnounceAt = at, &at
		m := bytes.Repeat([]byte{byte(0xA0 + i)}, 32)
		if err := f.store.Add(context.Background(), e, m); err != nil {
			t.Fatal(err)
		}
		f.material[e.ID] = m
	}
	old := materialOf
	materialOf = func(k keystore.Key) ([]byte, error) {
		if !keystore.Holds(k, f.material[k.ID]) {
			return nil, errors.New("not held")
		}
		return f.material[k.ID], nil
	}
	t.Cleanup(func() { materialOf = old })
	return f
}

func (f *fixture) log(event, who string, ids []cryptojob.KeyID) {
	f.logs = append(f.logs, logged{event, who, append([]cryptojob.KeyID(nil), ids...)})
}

func (f *fixture) noMaterialIn(t *testing.T, text string) {
	t.Helper()
	for _, m := range f.material {
		for _, form := range []string{string(m), hex.EncodeToString(m), base64.StdEncoding.EncodeToString(m)} {
			if strings.Contains(text, form) {
				t.Fatalf("key material appears in %q", text)
			}
		}
	}
}

func present(who string) func([]byte) (string, error) {
	return func(statement []byte) (string, error) {
		if string(statement) != "signed-by-"+who {
			return "", errors.New("the statement is not signed")
		}
		return who, nil
	}
}

func cryptojobIDs(ids []cryptojob.KeyID) []byte {
	var b bytes.Buffer
	for _, id := range ids {
		b.WriteString(string(id))
	}
	return b.Bytes()
}

type failing struct {
	keystore.Store
	list, get bool
}

func (f failing) List(ctx context.Context, p keystore.Purpose) ([]keystore.Entry, error) {
	if f.list {
		return nil, errors.New("list failed")
	}
	return f.Store.List(ctx, p)
}

func (f failing) Get(ctx context.Context, id cryptojob.KeyID) (keystore.Key, error) {
	if f.get {
		return keystore.Key{}, errors.New("get failed")
	}
	return f.Store.Get(ctx, id)
}

// exportCipher is the cipher of the memory key the store reader test keeps.
const exportCipher = "aes-256-gcm"

// folderModeGave checks one export into a folder of a closed mode: refused for an ordinary user, an owner-only file
// for root.
func folderModeGave(t *testing.T, root bool, name, path string, err error) {
	t.Helper()
	if !root {
		if err == nil {
			t.Fatalf("an export into a %s folder was accepted", name)
		}
		return
	}
	if err != nil {
		t.Fatalf("root's export into a %s folder was refused: %v", name, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("root's export into a %s folder wrote %q (%v), want an owner-only file", name, path, err)
	}
}
