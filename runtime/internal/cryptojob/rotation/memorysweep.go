package rotation

import (
	"encoding/base64"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// The memory store's side of the sweep: which values of a record are sealed, which key each names, and the record
// with those values sealed again under the newest key. A sealed field is base64 text of the FR-47 sealed bytes,
// bound to the tenant, the memory, the subject digest and the field name, as memory.Sealer writes it.

// Target is one memory and subject kind of one tenant: the unit the sweep pages through.
type Target struct {
	Tenant, Memory, Kind string
}

func (t Target) name() string { return t.Memory + "\x00" + t.Kind }

// LegacyKey is the bucket a count puts a value sealed before the sealed-format header in: it names no key.
const LegacyKey cryptojob.KeyID = "legacy"

// Bound is the context a sealed field is bound to: tenant, memory, subject digest and field name.
func Bound(key wire.Key, field string) []byte {
	return []byte(strings.Join([]string{key.Tenant, key.Memory, key.SubjectDigest, field}, "\x00"))
}

// KeyOfValue reads the key id from a sealed field's header without opening it; LegacyKey for a value with no
// header, false for a value that is not sealed text.
func KeyOfValue(value any) (cryptojob.KeyID, bool) {
	_, id, ok := sealedOf(value)
	return id, ok
}

// sealedOf gives a sealed field's bytes and the key id its header names. The key id length sits at byte 4, after the
// two magic bytes, the format version and the cipher id.
func sealedOf(value any) ([]byte, cryptojob.KeyID, bool) {
	text, ok := value.(string)
	if !ok {
		return nil, "", false
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, "", false
	}
	if !sealing.Tagged(data) {
		return data, LegacyKey, true
	}
	const lengthAt = 4
	if len(data) <= lengthAt {
		return nil, "", false
	}
	n := int(data[lengthAt])
	if n == 0 || len(data) < lengthAt+1+n {
		return nil, "", false
	}
	return data, cryptojob.KeyID(data[lengthAt+1 : lengthAt+1+n]), true
}

// sealedKeys counts the sealed values of a record by the key each names.
func sealedKeys(record wire.Record, into map[cryptojob.KeyID]int) {
	for _, field := range record.Body.Envelope.Sealed {
		if id, ok := KeyOfValue(record.Body.Fields[field]); ok {
			into[id]++
		}
	}
}

// reseal gives the record's body with every sealed value not under the current key opened and sealed again under
// it, and how many values it sealed again. A value already under the current key is left byte for byte. A value that
// does not open stops the record with a sentence naming the field's key id only.
func reseal(record wire.Record, ring cryptojob.KeyRing, current cryptojob.KeyID, now time.Time) (wire.Body, int,
	error,
) {
	body := record.Body
	fields := maps.Clone(body.Fields)
	n := 0
	for _, field := range body.Envelope.Sealed {
		data, id, ok := sealedOf(fields[field])
		if !ok || id == current {
			continue
		}
		context := Bound(record.Key, field)
		plain, _, err := sealing.Open(now, data, context, ring)
		if err != nil {
			return wire.Body{}, 0, fmt.Errorf("the re-lock sweep cannot open a value sealed under key %s: %w", id, err)
		}
		sealed, err := sealing.Seal(ring, now, plain, context)
		if err != nil {
			return wire.Body{}, 0, fmt.Errorf("the re-lock sweep cannot seal a value under key %s: %w", current, err)
		}
		fields[field] = base64.StdEncoding.EncodeToString(sealed)
		n++
	}
	body.Fields = fields
	return body, n, nil
}

// rekeyed gives a record's body with every sealed value moved from the record's key to another subject digest: each
// opened under its old binding and sealed under the current key bound to the new digest.
func rekeyed(record wire.Record, to wire.Key, ring cryptojob.KeyRing, now time.Time) (wire.Body, error) {
	body := record.Body
	fields := maps.Clone(body.Fields)
	for _, field := range body.Envelope.Sealed {
		data, id, ok := sealedOf(fields[field])
		if !ok {
			continue
		}
		plain, _, err := sealing.Open(now, data, Bound(record.Key, field), ring)
		if err != nil {
			return wire.Body{}, fmt.Errorf("re-keying cannot open a value sealed under key %s: %w", id, err)
		}
		sealed, err := sealing.Seal(ring, now, plain, Bound(to, field))
		if err != nil {
			return wire.Body{}, fmt.Errorf("re-keying cannot seal a value: %w", err)
		}
		fields[field] = base64.StdEncoding.EncodeToString(sealed)
	}
	body.Fields = fields
	return body, nil
}
