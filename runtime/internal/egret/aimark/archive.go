package aimark

import (
	"archive/tar"
	"bufio"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// The bounds of one unpacked source archive: at most maxFiles regular files and maxTotal bytes in all. A file over
// maxFileBytes is compared by its bytes alone and shows no lines.
const (
	maxFiles     = 20000
	maxTotal     = 256 << 20
	maxFileBytes = 1 << 20
)

// zstdMagic starts every zstd frame, such as the source.tar.zst the laptop sends.
const zstdMagic = "\x28\xb5\x2f\xfd"

// ErrZstd is the answer of ReadTar to a zstd-compressed archive.
var ErrZstd = errors.New("this server reads the AI diff from plain tar archives only; the source archive is " +
	"zstd-compressed, so bind a zstd reader in the connector wiring (aimark.Options.Unpack)")

// errTooBig is an archive past the bounds of one unpacked source.
var errTooBig = errors.New("the source archive is too big to compare; the full diff is on the laptop")

// Unpack reads a source archive into its regular files by path.
type Unpack func(archive io.Reader) (map[string][]byte, error)

// ReadTar is the Unpack of a plain ustar archive. Links, folders and other entries are skipped, every path is cleaned
// and kept relative, and a zstd archive is ErrZstd.
func ReadTar(archive io.Reader) (map[string][]byte, error) {
	buffered := bufio.NewReader(archive)
	if head, _ := buffered.Peek(len(zstdMagic)); string(head) == zstdMagic {
		return nil, ErrZstd
	}
	reader := tar.NewReader(buffered)
	files := map[string][]byte{}
	total := int64(0)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading the source archive: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		total += header.Size
		if len(files) >= maxFiles || total > maxTotal {
			return nil, errTooBig
		}
		body, err := io.ReadAll(io.LimitReader(reader, header.Size))
		if err != nil {
			return nil, fmt.Errorf("reading %s from the source archive: %w", header.Name, err)
		}
		files[strings.TrimPrefix(path.Clean("/"+header.Name), "/")] = body
	}
}
