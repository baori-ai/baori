package builder

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The unpacked source a build leaves in its build record for the AI diff (ruling on D-01M8C8QJHMB6TPFJJE6Z3ZEMTY):
// builds/<release hex>/source.tar, a plain tar of the source tree the sandbox unpacked, read by aimark with its
// plain tar reader. Go reads no zstd: the sandbox unpacked the archive, and the engine hands its tree back as a tar.
const (
	unpackedName  = "source.tar"
	sourceDir     = "/build/src"
	maxUnpacked   = 256 << 20
	maxUnpackedN  = 20000
	unpackedFirst = "src/"
)

// errUnpackedTooBig is a source tree past the bounds the AI diff reads.
var errUnpackedTooBig = errors.New("builder: the unpacked source is too big to keep for the AI diff")

// skipped says whether a path of the unpacked tree stays out of the diff: what the build made or fetched, never the
// person's or the AI's source.
func skipped(name string) bool {
	for _, folder := range []string{".baori", "node_modules", ".git"} {
		if name == folder || strings.HasPrefix(name, folder+"/") || strings.Contains(name, "/"+folder+"/") {
			return true
		}
	}
	return false
}

// keepUnpacked writes the plain tar of the source tree the build unpacked into the release's build record. It is
// best effort: a tree that cannot be read or kept leaves no file, and the AI diff then says it is not available.
func (b *Builder) keepUnpacked(ctx context.Context, run *sandboxRun, release string) {
	stream, err := b.docker.Archive(ctx, run.builder, sourceDir)
	if err != nil {
		return
	}
	defer func() { _ = stream.Close() }()
	_ = b.writeUnpacked(release, stream)
}

// writeUnpacked writes a tree tar into the build record through a temporary file and a rename, so the file is whole
// or absent.
func (b *Builder) writeUnpacked(release string, stream io.Reader) error {
	dir := b.recordDir(release)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "."+unpackedName+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	err = plainTree(temp, stream)
	if closed := temp.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(dir, unpackedName))
}

// plainTree copies the regular files of an engine archive of the source folder into a plain tar, each named relative
// to the source root, leaving out links, folders, climbing paths and what skipped names.
func plainTree(dst io.Writer, stream io.Reader) error {
	tr, tw := tar.NewReader(stream), tar.NewWriter(dst)
	var sizes treeSize
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return tw.Close()
		}
		if err != nil {
			return err
		}
		name, ok := plainName(header)
		if !ok {
			continue
		}
		if err := sizes.add(header.Size); err != nil {
			return err
		}
		if err := copyEntry(tw, tr, name, header.Size); err != nil {
			return err
		}
	}
}

// plainName is the name of a regular file of the archive relative to the source root, and false for a link, a
// folder, a climbing or absolute path and a skipped name.
func plainName(header *tar.Header) (string, bool) {
	name := strings.TrimPrefix(path.Clean(header.Name), unpackedFirst)
	if header.Typeflag != tar.TypeReg || strings.HasPrefix(name, "../") || path.IsAbs(name) || skipped(name) {
		return "", false
	}
	return name, true
}

// treeSize counts the bytes and files kept so far, and refuses a tree over the limits.
type treeSize struct {
	total int64
	count int
}

func (t *treeSize) add(size int64) error {
	t.total, t.count = t.total+size, t.count+1
	if t.total > maxUnpacked || t.count > maxUnpackedN {
		return errUnpackedTooBig
	}
	return nil
}

// copyEntry writes one file of the archive into the plain tar under its name.
func copyEntry(tw *tar.Writer, tr io.Reader, name string, size int64) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: size}); err != nil {
		return err
	}
	_, err := io.CopyN(tw, tr, size)
	return err
}

// Open opens the unpacked source of a source digest for the AI diff (aimark.Archives): the source.tar of a build
// record built from it. A source no kept build was made from is os.ErrNotExist.
func (b *Builder) Open(sourceDigest string) (io.ReadCloser, error) {
	b.mu.Lock()
	var releases []string
	for release, record := range b.images {
		if record.Source == sourceDigest {
			releases = append(releases, release)
		}
	}
	b.mu.Unlock()
	for _, release := range releases {
		file, err := os.Open(filepath.Join(b.recordDir(release), unpackedName))
		if err == nil {
			return file, nil
		}
	}
	return nil, fmt.Errorf("no build of the source %s kept its unpacked tree: %w", sourceDigest, os.ErrNotExist)
}
