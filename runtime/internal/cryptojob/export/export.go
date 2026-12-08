// Package export writes the customer's own keys from the key store to a file the customer names (FR-58, D179, C9).
// It runs only after the strict presence check has passed: the CLI (crypto:export-keys) asks for presence on every
// run and passes the presence-signed statement here, and Export verifies it before it reads a single key. The file
// is owner-only (0600), an existing path is refused, and the log holds who, the event and the key ids only, never
// key material; a refused presence attempt is logged too.
package export

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/internal/material"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
)

// The events Export logs. The logger stamps the time.
const (
	EventExported = "crypto.export-keys"
	EventRefused  = "crypto.export-keys.refused"
)

// The refusals, matched with errors.Is.
var (
	ErrPresence = errors.New("the presence check did not pass")
	ErrExists   = errors.New("the export path already exists")
	ErrNoKeys   = errors.New("the key store holds no keys")
	ErrMaterial = errors.New("the key store does not give key material for export")
)

// Format names the export file's shape.
const Format = "baori-key-export/1"

// File is the export file. Material appears only here, never in a log or error.
type File struct {
	Format     string    `json:"format"`
	ExportedBy string    `json:"exportedBy"`
	ExportedAt time.Time `json:"exportedAt"`
	Keys       []Key     `json:"keys"`
}

// Key is one exported key: its public record and its material.
type Key struct {
	ID         cryptojob.KeyID  `json:"id"`
	Algorithm  string           `json:"algorithm"`
	Purpose    keystore.Purpose `json:"purpose"`
	Generation string           `json:"generation,omitempty"`
	ValidFrom  time.Time        `json:"validFrom"`
	AnnounceAt *time.Time       `json:"announceAt,omitempty"`
	ValidTo    *time.Time       `json:"validTo,omitempty"`
	Public     []byte           `json:"public,omitempty"`
	Material   []byte           `json:"material"`
}

// purposes are the key purposes an export covers, in a fixed order.
func purposes() []keystore.Purpose {
	return []keystore.Purpose{
		keystore.PurposeServerSigning, keystore.PurposeMemorySeal, keystore.PurposeLinkSeal, keystore.PurposeHeldSeal,
	}
}

// materialOf reads a key's material for the export through the key store's export reader; a key with none is
// refused, naming the key id only.
//
//nolint:gochecknoglobals // the one seam to the key store's material reader
var materialOf = storeMaterial

func storeMaterial(k keystore.Key) ([]byte, error) {
	if held := material.Open(k.ForExport()); len(held) > 0 {
		return held, nil
	}
	return defaultMaterial(k)
}

func defaultMaterial(k keystore.Key) ([]byte, error) {
	return nil, fmt.Errorf("the key store gives no material for key %s; use a build whose key store exports keys: %w",
		k.ID, ErrMaterial)
}

//nolint:gochecknoglobals // the clock, replaced in tests
var now = time.Now

// Export verifies statement with verifyPresence and, only when it passes, writes every key in store to path as an
// owner-only file. It refuses an existing path, before and after the presence check. log gets the event, who and
// the key ids; a refused presence attempt is logged with no key ids.
func Export(
	ctx context.Context,
	store keystore.Store,
	statement []byte,
	verifyPresence func([]byte) (who string, err error),
	path string,
	log func(event string, who string, ids []cryptojob.KeyID),
) error {
	if log == nil {
		log = func(string, string, []cryptojob.KeyID) {}
	}
	if err := absent(path); err != nil {
		return err
	}
	if verifyPresence == nil {
		log(EventRefused, "", nil)
		return fmt.Errorf("the key export needs the presence check; run it again and confirm presence: %w", ErrPresence)
	}
	who, err := verifyPresence(statement)
	if err != nil || who == "" {
		log(EventRefused, who, nil)
		return fmt.Errorf("the key export was refused because the presence check did not pass; "+
			"run it again and confirm presence: %w", ErrPresence)
	}
	file, err := collect(ctx, store)
	if err != nil {
		log(EventRefused, who, nil)
		return err
	}
	file.ExportedBy, file.ExportedAt = who, now().UTC()
	if err := write(path, file); err != nil {
		log(EventRefused, who, nil)
		return err
	}
	ids := make([]cryptojob.KeyID, 0, len(file.Keys))
	for _, k := range file.Keys {
		ids = append(ids, k.ID)
	}
	log(EventExported, who, ids)
	return nil
}

func absent(path string) error {
	if path == "" {
		return errors.New("name the file to export the keys to")
	}
	if _, err := os.Lstat(path); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the file %s already exists; name a new file for the key export: %w", path, ErrExists)
	}
	return nil
}

func collect(ctx context.Context, store keystore.Store) (File, error) {
	file := File{Format: Format}
	for _, p := range purposes() {
		entries, err := store.List(ctx, p)
		if err != nil {
			return File{}, fmt.Errorf("the key store could not list the %s keys: %w", p, err)
		}
		for _, e := range entries {
			k, err := store.Get(ctx, e.ID)
			if err != nil {
				return File{}, fmt.Errorf("the key store could not read key %s: %w", e.ID, err)
			}
			material, err := materialOf(k)
			if err != nil {
				return File{}, err
			}
			file.Keys = append(file.Keys, Key{
				ID: k.ID, Algorithm: k.Algorithm, Purpose: k.Purpose, Generation: k.Generation,
				ValidFrom: k.ValidFrom, AnnounceAt: k.AnnounceAt, ValidTo: k.ValidTo,
				Public: k.Public, Material: material,
			})
		}
	}
	if len(file.Keys) == 0 {
		return File{}, fmt.Errorf("the key store holds no keys to export: %w", ErrNoKeys)
	}
	return file, nil
}

// write creates path owner-only and exclusively, so an existing file is never replaced, and removes it again when
// the write fails part way.
func write(path string, file File) error {
	body, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return errors.New("the key export could not be encoded")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the customer names the file
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("the file %s already exists; name a new file for the key export: %w", path, ErrExists)
	}
	if err != nil {
		return fmt.Errorf("the key export could not create %s; name a writable path", path)
	}
	_, err = f.Write(append(body, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("the key export could not write %s; check the disk and run it again", path)
	}
	return nil
}
