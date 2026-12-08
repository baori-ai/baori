// Package filestore keeps Baori's own keys in a folder, for Docker, self-hosted servers and local development (FR-17,
// chief ruling C11). Each key id has one file, created exclusively with mode 0600 and synced to disk; the record is its
// first line and each announce or retire marker is a line appended after it. A file is never rewritten, truncated or
// removed. The folder belongs on a persistent volume: Check refuses a folder that is not writable or that lacks a key
// the stored data names, and ContainerLayer tells doctor when the folder sits on the container's own writable layer.
//
// The package satisfies keystore.Backend without importing it: a create on a known id answers an error matching
// fs.ErrExist, and a read of an unknown id one matching fs.ErrNotExist. No key material is ever in an error.
package filestore

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

const (
	suffix   = ".key"
	fileMode = 0o600
	dirMode  = 0o700
)

// idPattern is a key id the folder can hold as a file name: public k1: ids and secret s1: ids alike.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,63}$`)

// ErrFolder refuses a key folder that cannot be used.
var ErrFolder = errors.New("the key folder cannot be used")

// Folder is the folder backend.
type Folder struct {
	dir string
}

// New opens the key folder at dir, making it with mode 0700 when it is missing.
func New(dir string) (*Folder, error) {
	if dir == "" {
		return nil, fmt.Errorf("%w: no folder is named; set the key folder to a path on a persistent volume", ErrFolder)
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("%w: %s cannot be made: %w", ErrFolder, dir, err)
	}
	return &Folder{dir: dir}, nil
}

// Dir is the folder's path.
func (f *Folder) Dir() string { return f.dir }

func (f *Folder) path(id cryptojob.KeyID) (string, error) {
	if !idPattern.MatchString(string(id)) {
		return "", fmt.Errorf("%w: key id %q is not 1 to 64 characters of letters, digits and :._-", ErrFolder, id)
	}
	return filepath.Join(f.dir, string(id)+suffix), nil
}

// line is one stored line: the length of the bytes, a colon and the bytes in base64, so a torn write is told apart.
func line(b []byte) []byte {
	return []byte(strconv.Itoa(len(b)) + ":" + base64.StdEncoding.EncodeToString(b) + "\n")
}

// Create writes a new key's file exclusively; a file already there is never touched.
func (f *Folder) Create(_ context.Context, id cryptojob.KeyID, record []byte) error {
	path, err := f.path(id)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode) //nolint:gosec // folder and checked id
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("key %s is already in the key folder: %w", id, fs.ErrExist)
	}
	if err != nil {
		return fmt.Errorf("%w: key %s cannot be created: %w", ErrFolder, id, err)
	}
	if err := write(file, line(record)); err != nil {
		return fmt.Errorf("%w: key %s cannot be written: %w", ErrFolder, id, err)
	}
	f.syncDir()
	return nil
}

func write(file *os.File, b []byte) error {
	_, err := file.Write(b)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

// syncDir makes the new file's name durable where the file system can sync a folder; the file itself is already
// synced, and a file system that cannot sync a folder is left to its own guarantees.
func (f *Folder) syncDir() {
	if dir, err := os.Open(f.dir); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
}

// Append adds a marker line at the end of a key's file. A line torn by a crash is closed off first, so it reads as
// damaged and is skipped instead of joining the new marker.
func (f *Folder) Append(_ context.Context, id cryptojob.KeyID, marker []byte) error {
	path, err := f.path(id)
	if err != nil {
		return err
	}
	held, err := os.ReadFile(path) //nolint:gosec // the path is the folder and a checked key id
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("key %s is not in the key folder: %w", id, fs.ErrNotExist)
	}
	if err != nil {
		return fmt.Errorf("%w: key %s cannot be read: %w", ErrFolder, id, err)
	}
	add := line(marker)
	if len(held) > 0 && held[len(held)-1] != '\n' {
		add = append([]byte("\n"), add...)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, fileMode) //nolint:gosec // as above
	if err != nil {
		return fmt.Errorf("%w: key %s cannot be opened to append: %w", ErrFolder, id, err)
	}
	if err := write(file, add); err != nil {
		return fmt.Errorf("%w: key %s marker cannot be written: %w", ErrFolder, id, err)
	}
	return nil
}

// Read gives a key's record and its markers in the order they were appended.
func (f *Folder) Read(_ context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	path, err := f.path(id)
	if err != nil {
		return nil, nil, err
	}
	held, err := os.ReadFile(path) //nolint:gosec // the path is the folder and a checked key id
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("key %s is not in the key folder: %w", id, fs.ErrNotExist)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%w: key %s cannot be read: %w", ErrFolder, id, err)
	}
	lines := parse(held)
	if len(lines) == 0 {
		return nil, nil, fmt.Errorf("%w: the file of key %s holds no whole record; restore it from a backup",
			ErrFolder, id)
	}
	return lines[0], lines[1:], nil
}

// parse reads the whole lines of a file. A line whose length does not match its bytes was torn and is skipped, as is
// a last line with no line end; the record line is first only when it is whole.
func parse(held []byte) [][]byte {
	out := [][]byte{}
	scanner := bufio.NewScanner(bytes.NewReader(held))
	scanner.Buffer(make([]byte, 0, len(held)+1), len(held)+1)
	whole := bytes.Count(held, []byte("\n"))
	for n := 0; n < whole && scanner.Scan(); n++ {
		size, text, found := strings.Cut(scanner.Text(), ":")
		want, err := strconv.Atoi(size)
		if !found || err != nil {
			if n == 0 {
				return nil
			}
			continue
		}
		b, err := base64.StdEncoding.DecodeString(text)
		if err != nil || len(b) != want {
			if n == 0 {
				return nil
			}
			continue
		}
		out = append(out, b)
	}
	return out
}

// IDs lists the key ids in the folder.
func (f *Folder) IDs(context.Context) ([]cryptojob.KeyID, error) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %s cannot be listed: %w", ErrFolder, f.dir, err)
	}
	ids := []cryptojob.KeyID{}
	for _, entry := range entries {
		name, found := strings.CutSuffix(entry.Name(), suffix)
		if found && entry.Type().IsRegular() && idPattern.MatchString(name) {
			ids = append(ids, cryptojob.KeyID(name))
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// Check is the start-up check (FR-18): the folder must be writable and must hold every key id the stored data names,
// such as the ids in the re-lock progress record. It answers in one sentence.
func (f *Folder) Check(named []cryptojob.KeyID) error {
	probe := make([]byte, 8)
	_, _ = rand.Read(probe)
	path := filepath.Join(f.dir, ".write-check-"+hex.EncodeToString(probe))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode) //nolint:gosec // our own probe name
	if err != nil {
		return fmt.Errorf("%w: the key folder %s is not writable, so new keys could not be kept; "+
			"mount it read-write on a persistent volume", ErrFolder, f.dir)
	}
	_ = file.Close()
	_ = os.Remove(path) // the probe is not a key
	missing := []string{}
	for _, id := range named {
		path, err := f.path(id)
		if err != nil {
			missing = append(missing, string(id))
			continue
		}
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, string(id))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: the key folder %s lacks key %s that stored data was sealed or signed under; "+
			"restore the folder from its backup before starting", ErrFolder, f.dir, strings.Join(missing, ", "))
	}
	return nil
}

// Persistent tells doctor whether the key folder is on its own mount rather than the container's writable layer. On a
// host with no mount table it is taken as persistent.
func (f *Folder) Persistent() bool {
	table, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return true
	}
	defer func() { _ = table.Close() }()
	return !ContainerLayer(f.dir, table)
}

// ContainerLayer reads a Linux mount table and says whether dir sits on the container's own writable layer: its
// nearest mount point is an overlay or aufs file system, which is lost with the container.
func ContainerLayer(dir string, mountinfo io.Reader) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	best, kind := "", ""
	scanner := bufio.NewScanner(mountinfo)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		dash := slices.Index(fields, "-")
		if len(fields) < 5 || dash < 0 || dash+1 >= len(fields) {
			continue
		}
		point := strings.ReplaceAll(fields[4], `\040`, " ")
		if within(abs, point) && len(point) >= len(best) {
			best, kind = point, fields[dash+1]
		}
	}
	return kind == "overlay" || kind == "aufs"
}

func within(path, point string) bool {
	return point == "/" || path == point || strings.HasPrefix(path, strings.TrimSuffix(point, "/")+"/")
}
