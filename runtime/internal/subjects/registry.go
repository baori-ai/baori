package subjects

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// Every store that keeps personal data registers itself here (I32): a module calls Register once as it starts, and
// show and erase reach it with no change to the command. A Service's own Parts come first; a registered part with the
// same name as one of them is left out, so nothing is erased twice.
var registry struct { //nolint:gochecknoglobals // the one place stores register with the erase
	mu      sync.Mutex
	parts   []hooks.SubjectPart
	holders []*Holder
}

// Register adds a store to every subject show and erase. A second part with the same name replaces the first, so a
// module that starts again does not register twice.
func Register(part hooks.SubjectPart) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.parts = slices.DeleteFunc(registry.parts, func(p hooks.SubjectPart) bool { return p.Name() == part.Name() })
	registry.parts = append(registry.parts, part)
}

// Registered gives the registered parts in the order they registered.
func Registered() []hooks.SubjectPart {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	return slices.Clone(registry.parts)
}

// Holder names copies an erase cannot reach that still hold the subject until a date, such as the signed releases a
// rollback keeps and the backups: the receipt lists each one so it never claims more than was done.
type Holder interface {
	Held(ctx context.Context, at time.Time) ([]contract.EraseReceiptHeldCopyDef, error)
}

// RegisterHolder adds a holder to every erase receipt and gives the function that takes it out again.
func RegisterHolder(holder Holder) (remove func()) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	entry := &holder
	registry.holders = append(registry.holders, entry)
	return func() {
		registry.mu.Lock()
		defer registry.mu.Unlock()
		registry.holders = slices.DeleteFunc(registry.holders, func(h *Holder) bool { return h == entry })
	}
}

// Unregister takes a part out of every later show and erase by its name, as a module that stops serving does.
func Unregister(name string) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.parts = slices.DeleteFunc(registry.parts, func(p hooks.SubjectPart) bool { return p.Name() == name })
}

// parts are the Service's own Parts, then every registered part whose name is not one of them.
func (s *Service) parts() []hooks.SubjectPart {
	all := slices.Clone(s.Parts)
	for _, part := range Registered() {
		if !slices.ContainsFunc(all, func(p hooks.SubjectPart) bool { return p.Name() == part.Name() }) {
			all = append(all, part)
		}
	}
	return all
}

// ErrNoSalt marks a guard with no erase salt, which cannot write a receipt that hides the subject.
var ErrNoSalt = errors.New("this guard has no erase salt, so it cannot write an erase receipt")

// The receipt's names for the records the service erases itself, before its parts.
const (
	partRecords  = "memory_records"
	partRuns     = "runs"
	partPassages = "knowledge_passages"
	partFiles    = "run_files"
)

// ReceiptOptions is what an erase receipt needs: the reference of the request, the salt the fingerprint is made with
// (it never leaves the guard) and the holders of copies the erase cannot reach, beside the registered ones.
type ReceiptOptions struct {
	Ref     string
	Salt    []byte
	Holders []Holder
}

// EraseWithReceipt erases the subject as Erase does and gives the erase receipt: the request reference, the salted
// fingerprint of the subject, how many records each part erased and the copies that still hold the subject with their
// dates. The receipt never holds the subject's id, name or email.
func (s *Service) EraseWithReceipt(ctx context.Context, asked Asked, o ReceiptOptions) (contract.EraseReceipt, error) {
	if len(o.Salt) == 0 {
		return contract.EraseReceipt{}, fmt.Errorf("%w; set the erase salt and erase again", ErrNoSalt)
	}
	erased, err := s.Erase(ctx, asked)
	if err != nil {
		return contract.EraseReceipt{}, err
	}
	fingerprint, err := FingerprintChecked(o.Salt, erased.Kind, erased.Digest)
	if err != nil {
		return contract.EraseReceipt{}, err
	}
	at := s.now().UTC()
	receipt := contract.EraseReceipt{
		SchemaVersion: "1.0.0", DocType: "baori.erase-receipt", RequestRef: o.Ref, Scope: "subject",
		SubjectFingerprint: fingerprint,
		ErasedAt:           contract.UtcTime(at.Format(time.RFC3339Nano)), Parts: ReceiptParts(erased),
		StillHeld: []contract.EraseReceiptHeldCopyDef{},
	}
	registry.mu.Lock()
	holders := make([]Holder, 0, len(registry.holders)+len(o.Holders))
	for _, entry := range registry.holders {
		holders = append(holders, *entry)
	}
	registry.mu.Unlock()
	holders = append(holders, o.Holders...)
	for _, holder := range holders {
		held, err := holder.Held(ctx, at)
		if err != nil {
			return contract.EraseReceipt{}, fmt.Errorf("the erase ran, but a copy that still holds the subject "+
				"could not be listed; erase again to get the receipt: %w", err)
		}
		receipt.StillHeld = append(receipt.StillHeld, held...)
	}
	return receipt, nil
}

// ErrEmptySalt marks an erase receipt salt with no bytes, which would give every subject one fingerprint.
var ErrEmptySalt = errors.New("the erase receipt salt is empty; set one before erasing")

// FingerprintChecked is the salted fingerprint a receipt names the subject by: an HMAC of the kind and the subject's
// digest under the salt, so the receipt cannot be traced back to the person without the salt. It is the keyedDigest
// job, byte-identical to the HMAC-SHA256 it always was. An empty salt gives ErrEmptySalt.
func FingerprintChecked(salt []byte, kind, digest string) (contract.Digest, error) {
	tag, err := cryptojob.KeyedDigest(cryptojob.RawSecret(salt), []byte(kind+"\x00"+digest))
	if err != nil {
		return "", ErrEmptySalt
	}
	return contract.Digest("sha256:" + hex.EncodeToString(tag)), nil
}

// Fingerprint is FingerprintChecked for a salt EraseWithReceipt has already refused when empty. An empty one here is a
// programming error and panics with ErrEmptySalt's sentence rather than give every subject one fingerprint.
func Fingerprint(salt []byte, kind, digest string) contract.Digest {
	fingerprint, err := FingerprintChecked(salt, kind, digest)
	if err != nil {
		panic("erase receipt fingerprint: " + err.Error()) //nolint:forbidigo // the caller refuses an empty salt first
	}
	return fingerprint
}

// ReceiptParts lists what each part erased under its receipt name, the service's own records first, then the parts in
// name order. The runtime road's erase receipt lists a subject erase the guard ran with it.
func ReceiptParts(erased Erased) []contract.EraseReceiptErasedPartDef {
	parts := []contract.EraseReceiptErasedPartDef{
		{Part: partRecords, Erased: int64(erased.Records)},
		{Part: partRuns, Erased: int64(erased.Runs)},
		{Part: partPassages, Erased: int64(erased.Passages)},
		{Part: partFiles, Erased: int64(erased.Files)},
	}
	names := make([]string, 0, len(erased.Parts))
	for name := range erased.Parts {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		parts = append(parts, contract.EraseReceiptErasedPartDef{
			Part: contract.Name(receiptName(name)), Erased: int64(erased.Parts[name]),
		})
	}
	return parts
}

// notName is what a part name may not hold in a receipt, whose names are lower case with no spaces.
var notName = regexp.MustCompile(`[^a-z0-9_.-]+`)

// receiptName is a part's name as a receipt name: lower case, every run of other characters one underscore.
func receiptName(name string) string {
	clean := strings.Trim(notName.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if clean == "" || clean[0] < 'a' || clean[0] > 'z' {
		clean = "part_" + clean
	}
	return clean[:min(len(clean), 63)]
}

// noted is a part that can say what its erase could not reach, such as records under memory keys older than the
// previous one.
type noted interface{ Note() string }

// appendNote adds the part's note to the erase answer when the part has one to say.
func appendNote(notes []string, part hooks.SubjectPart) []string {
	if n, ok := part.(noted); ok && n.Note() != "" {
		return append(notes, n.Note())
	}
	return notes
}
