// Package sources serves PUT /_baori/v1/sources/{source_digest}, the route that takes a release's source archive on
// the customer's own server, keeps the archives on the state volume and sweeps the ones no release needs any more.
// The signed release bundle in the request is the authentication: nothing is read from the body until the bundle names
// this digest and its signer is in the current trust policy. No token or password is involved.
package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The files of one stored source, beside each other under <state>/sources: the archive and the release bundle that
// let it in. Temp files live in their own folder under it and are swept at start.
const (
	foldername    = "sources"
	tempname      = ".tmp"
	archiveSuffix = ".tar.zst"
	bundleSuffix  = ".sigstore.json"
)

var digestPattern = regexp.MustCompile(`^sha256:([0-9a-f]{64})$`)

// Store keeps source archives under the connector's state folder as sources/<hex>.tar.zst with the release bundle
// beside it as sources/<hex>.sigstore.json. It is content addressed: the digest is the only key, a second write of a
// stored digest is a no-op, and a body whose digest differs is refused and leaves nothing. It implements
// chain.SourceStore.
type Store struct {
	root     string
	MaxBytes int64
	// Floor is what the state volume keeps free beside every upload reserved; free reads the volume's free bytes.
	Floor    int64
	free     func(dir string) (uint64, error)
	mu       sync.Mutex
	reserved int64
	writing  [64]sync.Mutex
}

// BodyError is a failure reading the upload body, such as a connection cut off halfway. Put leaves nothing behind.
type BodyError struct{ Err error }

// Error says what happened.
func (e *BodyError) Error() string {
	return "reading the source archive stopped before the end: " + e.Err.Error()
}

// Unwrap gives the read error, so a body limit can be told apart.
func (e *BodyError) Unwrap() error { return e.Err }

// NewStore opens the sources folder under dir, creating it, and removes any temp file a stopped upload left. A folder
// the connector cannot write is state-not-writable, with a sentence that names the folder.
func NewStore(dir string) (*Store, error) {
	root := filepath.Join(dir, foldername)
	if err := os.MkdirAll(filepath.Join(root, tempname), 0o700); err != nil {
		return nil, fmt.Errorf("the source folder %s is not writable; make it writable for the connector or set "+
			"BAORI_CONNECTOR_DIR to a folder that is: %w", root, err)
	}
	s := &Store{root: root, MaxBytes: chain.SourceMaxBody, Floor: DefaultFloor, free: freeBytes}
	if err := s.clearTemp(); err != nil {
		return nil, err
	}
	if err := s.clearOrphans(); err != nil {
		return nil, err
	}
	return s, nil
}

// clearOrphans removes a release bundle whose archive is not there: what a stop between the two renames of a write
// leaves.
func (s *Store) clearOrphans() error {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return fmt.Errorf("listing the source folder %s: %w", s.root, err)
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), bundleSuffix)
		if !ok {
			continue
		}
		if _, err := os.Stat(s.archive(name)); errors.Is(err, fs.ErrNotExist) {
			if err := os.Remove(filepath.Join(s.root, entry.Name())); err != nil {
				return fmt.Errorf("removing a release bundle with no archive in %s: %w", s.root, err)
			}
		}
	}
	return nil
}

func (s *Store) clearTemp() error {
	temp := filepath.Join(s.root, tempname)
	entries, err := os.ReadDir(temp)
	if err != nil {
		return fmt.Errorf("reading the source temp folder %s: %w", temp, err)
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(temp, entry.Name())); err != nil {
			return fmt.Errorf("removing a stopped upload in %s: %w", temp, err)
		}
	}
	return nil
}

func hexOf(digest string) (string, bool) {
	match := digestPattern.FindStringSubmatch(digest)
	if match == nil {
		return "", false
	}
	return match[1], true
}

func (s *Store) archive(hexDigest string) string {
	return filepath.Join(s.root, hexDigest+archiveSuffix)
}

func (s *Store) bundle(hexDigest string) string {
	return filepath.Join(s.root, hexDigest+bundleSuffix)
}

// Has reports whether the archive of a digest is stored. A digest that is not sha256 and 64 lowercase hex digits is
// never stored.
func (s *Store) Has(digest string) bool {
	hexDigest, ok := hexOf(digest)
	if !ok {
		return false
	}
	info, err := os.Stat(s.archive(hexDigest)) //nolint:gosec,nolintlint // hexOf lets 64 hex digits alone through
	return err == nil && info.Mode().IsRegular()
}

// Open reads a stored archive.
func (s *Store) Open(digest string) (io.ReadCloser, error) {
	hexDigest, ok := hexOf(digest)
	if !ok {
		return nil, chain.Refuse("digest-mismatch")
	}
	return os.Open(s.archive(hexDigest))
}

// Put streams body through sha256 and a size limit into a temp file and keeps it only when its digest equals digest.
// The bundle is written first and the archive is renamed last, so an archive in sources/ always has its bundle. A
// digest already stored is a no-op that reads nothing. A body that differs is digest-mismatch, one over the limit is
// body-too-large, and one that stops early is a BodyError; each leaves nothing in sources/ or its temp folder.
func (s *Store) Put(ctx context.Context, digest string, bundle []byte, body io.Reader) error {
	hexDigest, ok := hexOf(digest)
	if !ok {
		return chain.Refuse("digest-mismatch")
	}
	unlock := s.lock(hexDigest)
	defer unlock()
	if s.Has(digest) {
		return nil
	}
	temp, err := os.CreateTemp(filepath.Join(s.root, tempname), "upload-*")
	if err != nil {
		return fmt.Errorf("creating a temp file for the source upload: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }() //nolint:gosec,nolintlint // a temp name the store made
	if err := s.copyChecked(ctx, temp, digest, body); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("flushing the source upload to disk: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("closing the source upload: %w", err)
	}
	return s.keep(temp.Name(), hexDigest, bundle)
}

func (s *Store) copyChecked(ctx context.Context, dst io.Writer, digest string, body io.Reader) error {
	sum := sha256.New()
	limit := s.MaxBytes
	n, err := io.Copy(io.MultiWriter(dst, sum), &limited{ctx: ctx, r: io.LimitReader(body, limit+1)})
	if err != nil {
		return &BodyError{Err: err}
	}
	if n > limit {
		return chain.Refuse(chain.CodeBodyTooLarge)
	}
	if "sha256:"+hex.EncodeToString(sum.Sum(nil)) != digest {
		return chain.Refuse("digest-mismatch")
	}
	return nil
}

// limited stops a read when the request is cancelled, so a cut off upload ends and cleans up.
type limited struct {
	ctx context.Context
	r   io.Reader
}

func (l *limited) Read(p []byte) (int, error) {
	if err := l.ctx.Err(); err != nil {
		return 0, err
	}
	return l.r.Read(p)
}

// keep renames the bundle and then the archive into place. Writes of one digest hold its lock, so the bundle a failed
// archive rename removes is always this write's own.
func (s *Store) keep(tempPath, hexDigest string, bundle []byte) error {
	bundleTemp, err := os.CreateTemp(filepath.Join(s.root, tempname), "bundle-*")
	if err != nil {
		return fmt.Errorf("creating a temp file for the release bundle: %w", err)
	}
	defer func() { _ = os.Remove(bundleTemp.Name()) }() //nolint:gosec,nolintlint // a temp name the store made
	_, werr := bundleTemp.Write(bundle)
	if err := errors.Join(werr, bundleTemp.Close()); err != nil {
		return fmt.Errorf("writing the release bundle: %w", err)
	}
	//nolint:gosec,nolintlint // hexOf lets 64 hex digits alone through
	if err := os.Rename(bundleTemp.Name(), s.bundle(hexDigest)); err != nil {
		return fmt.Errorf("storing the release bundle: %w", err)
	}
	//nolint:gosec,nolintlint // hexOf lets 64 hex digits alone through
	if err := os.Rename(tempPath, s.archive(hexDigest)); err != nil {
		_ = os.Remove(s.bundle(hexDigest))
		return fmt.Errorf("storing the source archive: %w", err)
	}
	return syncDir(s.root)
}

// syncDir flushes a folder, so the renames in it survive a power loss.
func syncDir(dir string) error {
	folder, err := os.Open(dir) //nolint:gosec // the store's own folder
	if err != nil {
		return fmt.Errorf("opening the source folder to flush it: %w", err)
	}
	err = folder.Sync()
	return errors.Join(err, folder.Close())
}

// lock serialises the writes and removals of one digest, so two uploads of the same archive never undo each other's
// renames. Digests share 64 locks by their first two hex digits, which bounds the locks whatever is uploaded.
func (s *Store) lock(hexDigest string) func() {
	one := &s.writing[(hexValue(hexDigest[0])<<4|hexValue(hexDigest[1]))%uint8(len(s.writing))]
	one.Lock()
	return one.Unlock
}

func hexValue(c byte) uint8 {
	if c >= 'a' {
		return c - 'a' + 10
	}
	return c - '0'
}

// Remove deletes a stored archive and its bundle. A digest not stored is not an error.
func (s *Store) Remove(digest string) error {
	hexDigest, ok := hexOf(digest)
	if !ok {
		return chain.Refuse("digest-mismatch")
	}
	unlock := s.lock(hexDigest)
	defer unlock()
	err := os.Remove(s.archive(hexDigest))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the source archive %s: %w", digest, err)
	}
	if err := os.Remove(s.bundle(hexDigest)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the release bundle of %s: %w", digest, err)
	}
	return nil
}

// List gives every stored archive with its size and when it was stored, in name order.
func (s *Store) List() ([]chain.SourceEntry, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, fmt.Errorf("listing the source folder %s: %w", s.root, err)
	}
	var out []chain.SourceEntry
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), archiveSuffix)
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", entry.Name(), err)
		}
		out = append(out, chain.SourceEntry{Digest: "sha256:" + name, SizeBytes: info.Size(), StoredAt: info.ModTime().UTC()})
	}
	return out, nil
}

var _ chain.SourceStore = (*Store)(nil)
