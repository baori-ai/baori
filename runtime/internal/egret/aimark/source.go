// Package aimark is "changed by the AI" (AF-D109, FR-37): Source implements seams.DiffSource over the gate's ledger
// and the uploaded source archives. The mark counts the test-key releases of an environment since its last
// person-signed release, and the AI diff is a hand-written Myers line diff between the source of that release and the
// source of the newest one.
package aimark

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Admissions lists an environment's last person-signed release and every release after it (gate.Ledger).
type Admissions interface {
	AdmittedSince(environment string) ([]gate.Admitted, error)
}

// ErrUnavailable is the answer of AIDiff when the unpacked source of a release is not on this server.
var ErrUnavailable = errors.New("the unpacked source of a release is not on this server, so its diff is not available")

// Archives opens the unpacked source of a release by its source digest: the plain tar of the unpacked tree the
// server builder writes into the build record (ruling on D-01M8C8QJHMB6TPFJJE6Z3ZEMTY). Go reads no zstd here.
type Archives interface {
	Open(digest string) (io.ReadCloser, error)
}

// Options are what the mark and the diff read: the gate's ledger, the source archives and how an archive is
// unpacked (nil is ReadTar).
type Options struct {
	Ledger  Admissions
	Sources Archives
	Unpack  Unpack
}

// Source is the AI mark and diff of the releases this server admitted (seams.DiffSource).
type Source struct {
	opts Options
}

var _ seams.DiffSource = (*Source)(nil)

// New gives the source.
func New(opts Options) *Source {
	if opts.Unpack == nil {
		opts.Unpack = ReadTar
	}
	return &Source{opts: opts}
}

// Mark counts the test-key releases of the environment since its last person-signed one and names that release and
// the newest. With no person-signed release it counts every test-key release.
func (s *Source) Mark(_ context.Context, environment string) (seams.AIMark, error) {
	since, err := s.opts.Ledger.AdmittedSince(environment)
	if err != nil {
		return seams.AIMark{}, fmt.Errorf("reading the admitted releases of %s: %w", environment, err)
	}
	mark := seams.AIMark{Environment: environment}
	for i, one := range since {
		if i == 0 && one.Signer == seams.SignerPerson {
			mark.LastPersonSigned = one.Digest
		}
		if one.Signer == seams.SignerTestKey {
			mark.ReleasesByAI++
		}
		mark.Current = one.Digest
	}
	return mark, nil
}

// AIDiff is the line diff from the source of the environment's last person-signed release to the source of its
// newest release, with every changed file and at most maxLines changed lines. With no person-signed release, no
// release after it or a release with no source, there is no diff: seams.ErrNotFound.
func (s *Source) AIDiff(_ context.Context, environment string, maxLines int) (seams.Diff, error) {
	since, err := s.opts.Ledger.AdmittedSince(environment)
	if err != nil {
		return seams.Diff{}, fmt.Errorf("reading the admitted releases of %s: %w", environment, err)
	}
	if len(since) < 2 || since[0].Signer != seams.SignerPerson {
		return seams.Diff{}, seams.ErrNotFound
	}
	from, to := since[0].SourceDigest, since[len(since)-1].SourceDigest
	if from == "" || to == "" {
		return seams.Diff{}, seams.ErrNotFound
	}
	before, err := s.files(from)
	if err != nil {
		return seams.Diff{}, err
	}
	after, err := s.files(to)
	if err != nil {
		return seams.Diff{}, err
	}
	diff := Between(before, after, maxLines)
	diff.FromSource, diff.ToSource = from, to
	return diff, nil
}

func (s *Source) files(digest string) (map[string][]byte, error) {
	archive, err := s.opts.Sources.Open(digest)
	if err != nil {
		return nil, fmt.Errorf("opening the source %s: %w: %w", digest, ErrUnavailable, err)
	}
	defer func() { _ = archive.Close() }()
	files, err := s.opts.Unpack(archive)
	if err != nil {
		return nil, fmt.Errorf("unpacking the source %s: %w", digest, err)
	}
	return files, nil
}

// Between diffs two unpacked sources: every changed file in path order with its added and removed line counts, and
// the changed lines in order up to maxLines, with the total and whether lines were cut. A file that is binary or over
// maxFileBytes is listed with no lines.
func Between(before, after map[string][]byte, maxLines int) seams.Diff {
	paths := make([]string, 0, len(before)+len(after))
	for name := range before {
		paths = append(paths, name)
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			paths = append(paths, name)
		}
	}
	slices.Sort(paths)
	var diff seams.Diff
	for _, name := range paths {
		old, now := before[name], after[name]
		if bytes.Equal(old, now) {
			continue
		}
		diff.Files = append(diff.Files, fileDiff(&diff, name, old, now, maxLines))
	}
	diff.Cut = diff.TotalLines > len(diff.Lines)
	return diff
}

// fileDiff adds the changed lines of one file to the diff, up to maxLines in all, and gives the file's counts. A
// binary or oversized file adds none.
func fileDiff(diff *seams.Diff, name string, old, now []byte, maxLines int) seams.DiffFile {
	file := seams.DiffFile{Path: name}
	if !textual(old) || !textual(now) {
		return file
	}
	for _, e := range lineDiff(lines(old), lines(now)) {
		if e.op == ' ' {
			continue
		}
		count(&file, e.op)
		diff.TotalLines++
		if len(diff.Lines) < maxLines {
			diff.Lines = append(diff.Lines, seams.DiffLine{Op: e.op, File: name, Text: e.text})
		}
	}
	return file
}

func count(file *seams.DiffFile, op byte) {
	if op == '+' {
		file.Added++
		return
	}
	file.Removed++
}

// textual reports whether a file is compared line by line: no NUL byte and no larger than maxFileBytes.
func textual(raw []byte) bool {
	return len(raw) <= maxFileBytes && bytes.IndexByte(raw, 0) < 0
}

// lines splits a file into its lines; a last line with no newline is a line too.
func lines(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}
