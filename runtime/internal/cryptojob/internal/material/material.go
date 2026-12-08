// Package material holds a key's material sealed for the presence-gated key export (FR-36). Go's internal rule lets
// only packages under internal/cryptojob import it, and TestOnlyTheKeyStoreAndTheExportImportMaterial narrows that to
// the key store, which seals, and the export, which opens: any other package can hold a Held but never read it.
package material

import "fmt"

// Held is a copy of a key's material that only Open reads. Printing it shows nothing of the bytes.
type Held struct{ bytes []byte }

// Hold seals a copy of material, so a later change to either side never reaches the other.
func Hold(b []byte) Held { return Held{bytes: append([]byte(nil), b...)} }

// Open gives a copy of the held material, for the key export to write to the owner-only export file and nowhere else.
func Open(h Held) []byte { return append([]byte(nil), h.bytes...) }

// String names the value without its bytes.
func (h Held) String() string { return fmt.Sprintf("key material (%d bytes, not shown)", len(h.bytes)) }

// Format writes String for every verb, %#v included, so no verb prints the bytes.
func (h Held) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(h.String())) }
