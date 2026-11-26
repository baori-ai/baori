package aimark

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

const (
	staging = "staging"
	readme  = "README.md"
	refund  = "app/refund.ts"
	hi      = "hi\n"
)

// ledger is a fake gate ledger answering AdmittedSince from its list.
type ledger struct {
	since []gate.Admitted
	err   error
}

func (l ledger) AdmittedSince(string) ([]gate.Admitted, error) { return l.since, l.err }

// archives holds tar archives by digest.
type archives map[string][]byte

func (a archives) Open(digest string) (io.ReadCloser, error) {
	raw, ok := a[digest]
	if !ok {
		return nil, seams.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}

// tarOf packs files into a tar archive, with a folder and a link the reader must skip.
func tarOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	_ = w.WriteHeader(&tar.Header{Name: "src/", Typeflag: tar.TypeDir, Mode: 0o755})
	_ = w.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	for name, body := range files {
		if err := w.WriteHeader(&tar.Header{
			Name: name, Typeflag: tar.TypeReg, Mode: 0o644,
			Size: int64(len(body)),
		}); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	_ = w.Close()
	return out.Bytes()
}

// twoAIReleases is a person-signed release and two test-key releases after it, each with its own source.
func twoAIReleases(t *testing.T) (*Source, ledger) {
	t.Helper()
	l := ledger{since: []gate.Admitted{
		{Digest: "sha256:r1", SourceDigest: "s1", Environment: staging, Signer: seams.SignerPerson},
		{Digest: "sha256:r2", SourceDigest: "s2", Environment: staging, Signer: seams.SignerTestKey},
		{Digest: "sha256:r3", SourceDigest: "s3", Environment: staging, Signer: seams.SignerTestKey},
	}}
	src := archives{
		"s1": tarOf(t, map[string]string{refund: "a\nb\nc\n", readme: hi, "gone.ts": "x\n"}),
		"s2": tarOf(t, map[string]string{refund: "a\nB\nc\n", readme: hi}),
		"s3": tarOf(t, map[string]string{refund: "a\nB\nc\nd\n", readme: hi, "new.ts": "n"}),
	}
	return New(Options{Ledger: l, Sources: src}), l
}

// @obligation UE-27
// TestUE27TwoTestKeyReleasesAfterAPersonReadAsTwoByTheAI proves AC-38: after two test-key releases following a
// person-signed one the mark counts 2 and the diff matches the two sources: every changed file with its counts and
// the changed lines.
func TestUE27TwoTestKeyReleasesAfterAPersonReadAsTwoByTheAI(t *testing.T) {
	source, _ := twoAIReleases(t)
	mark, err := source.Mark(context.Background(), staging)
	want := seams.AIMark{Environment: staging, ReleasesByAI: 2, LastPersonSigned: "sha256:r1", Current: "sha256:r3"}
	if err != nil || mark != want {
		t.Fatalf("got %+v, %v, want 2 releases by the AI since r1", mark, err)
	}
	diff, err := source.AIDiff(context.Background(), staging, 2000)
	if err != nil || diff.FromSource != "s1" || diff.ToSource != "s3" || diff.Cut {
		t.Fatalf("got %+v, %v, want the diff from s1 to s3", diff, err)
	}
	files := []seams.DiffFile{
		{Path: refund, Added: 2, Removed: 1},
		{Path: "gone.ts", Removed: 1},
		{Path: "new.ts", Added: 1},
	}
	if !slices.Equal(diff.Files, files) {
		t.Fatalf("got files %+v, want %+v", diff.Files, files)
	}
	if got := linesOf(diff); got != "-app/refund.ts:b|+app/refund.ts:B|+app/refund.ts:d|-gone.ts:x|+new.ts:n" ||
		diff.TotalLines != 5 {
		t.Fatalf("got %s (%d), want the changed lines", got, diff.TotalLines)
	}
	seamstest.DiffSource(t, source, staging)
}

func linesOf(diff seams.Diff) string {
	text := make([]string, 0, len(diff.Lines))
	for _, line := range diff.Lines {
		text = append(text, string(line.Op)+line.File+":"+line.Text)
	}
	return strings.Join(text, "|")
}

// @obligation UE-27
// TestUE27ADiffOverTheLimitSaysItWasCut proves AC-39 at the source: every file is listed with its counts while only
// the first lines asked for are given, with the total.
func TestUE27ADiffOverTheLimitSaysItWasCut(t *testing.T) {
	before, after := map[string][]byte{}, map[string][]byte{}
	for _, name := range []string{"a.ts", "b.ts"} {
		before[name] = []byte(strings.Repeat("old\n", 1500))
		after[name] = []byte(strings.Repeat("new\n", 1500))
	}
	diff := Between(before, after, 2000)
	if len(diff.Files) != 2 || diff.Files[1].Added != 1500 || len(diff.Lines) != 2000 || diff.TotalLines != 6000 ||
		!diff.Cut {
		t.Fatalf("got %d files, %d lines of %d, cut %v", len(diff.Files), len(diff.Lines), diff.TotalLines, diff.Cut)
	}
}

// @obligation UE-27
// TestUE27BinaryAndHugeFilesAreListedWithNoLines proves a binary or oversized file that changed is listed with no
// lines.
func TestUE27BinaryAndHugeFilesAreListedWithNoLines(t *testing.T) {
	huge := bytes.Repeat([]byte("a\n"), maxFileBytes)
	diff := Between(map[string][]byte{"logo.png": {0, 1}, "big.txt": huge},
		map[string][]byte{"logo.png": {0, 2}, "big.txt": append(huge, 'b')}, 10)
	if len(diff.Files) != 2 || diff.TotalLines != 0 || diff.Files[0].Added != 0 {
		t.Fatalf("got %+v, want two files with no lines", diff)
	}
}

// @obligation UE-27
// TestUE27NoPersonSignedReleaseHasNoDiff proves an environment with no person-signed release counts every test-key
// release and has no diff, and one with no release after the person-signed one has none either.
func TestUE27NoPersonSignedReleaseHasNoDiff(t *testing.T) {
	onlyAI := New(Options{Ledger: ledger{since: []gate.Admitted{
		{Digest: "r1", Signer: seams.SignerTestKey}, {Digest: "r2", Signer: seams.SignerCI},
	}}, Sources: archives{}})
	mark, _ := onlyAI.Mark(context.Background(), staging)
	if mark.ReleasesByAI != 1 || mark.LastPersonSigned != "" || mark.Current != "r2" {
		t.Fatalf("got %+v, want 1 release by the AI and no person", mark)
	}
	if _, err := onlyAI.AIDiff(context.Background(), staging, 10); !errors.Is(err, seams.ErrNotFound) {
		t.Fatalf("got %v, want no diff", err)
	}
	noSource := New(Options{Ledger: ledger{since: []gate.Admitted{
		{Digest: "r1", Signer: seams.SignerPerson}, {Digest: "r2", Signer: seams.SignerTestKey},
	}}, Sources: archives{}})
	if _, err := noSource.AIDiff(context.Background(), staging, 10); !errors.Is(err, seams.ErrNotFound) {
		t.Fatalf("got %v for releases with no source, want no diff", err)
	}
	empty := New(Options{Ledger: ledger{}, Sources: archives{}})
	if mark, err := empty.Mark(context.Background(), staging); err != nil || mark.ReleasesByAI != 0 {
		t.Fatalf("got %+v, %v for no release", mark, err)
	}
}

// TestSourceFailuresAreErrors proves a ledger, an archive or an unpack that fails is an error.
func TestSourceFailuresAreErrors(t *testing.T) {
	broken := New(Options{Ledger: ledger{err: errors.New("disk")}, Sources: archives{}})
	if _, err := broken.Mark(context.Background(), staging); err == nil {
		t.Fatal("got a mark from a broken ledger")
	}
	if _, err := broken.AIDiff(context.Background(), staging, 1); err == nil {
		t.Fatal("got a diff from a broken ledger")
	}
	source, l := twoAIReleases(t)
	missingFrom := New(Options{Ledger: l, Sources: archives{}})
	if _, err := missingFrom.AIDiff(context.Background(), staging, 1); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v with no unpacked source, want ErrUnavailable", err)
	}
	missingTo := New(Options{Ledger: l, Sources: archives{"s1": source.opts.Sources.(archives)["s1"]}})
	if _, err := missingTo.AIDiff(context.Background(), staging, 1); err == nil {
		t.Fatal("got a diff with no newest archive")
	}
	zstd := New(Options{Ledger: l, Sources: archives{"s1": append([]byte{0x28, 0xb5, 0x2f, 0xfd}, 0)}})
	if _, err := zstd.AIDiff(context.Background(), staging, 1); !errors.Is(err, ErrZstd) {
		t.Fatalf("got %v, want ErrZstd", err)
	}
}

// TestReadTarCleansPathsAndRefusesBrokenOrHugeArchives proves the tar reader keeps paths relative, refuses a cut
// archive and stops past its bounds.
func TestReadTarCleansPathsAndRefusesBrokenOrHugeArchives(t *testing.T) {
	files, err := ReadTar(bytes.NewReader(tarOf(t, map[string]string{"../../etc/x": "1", "/abs/y": "2"})))
	if err != nil || string(files["etc/x"]) != "1" || string(files["abs/y"]) != "2" || len(files) != 2 {
		t.Fatalf("got %v, %v, want cleaned relative paths and no link", files, err)
	}
	whole := tarOf(t, map[string]string{"a": strings.Repeat("x", 2048)})
	if _, err := ReadTar(bytes.NewReader(whole[:1536+100])); err == nil {
		t.Fatal("got a cut archive read")
	}
	if _, err := ReadTar(bytes.NewReader([]byte(strings.Repeat("z", 600)))); err == nil {
		t.Fatal("got junk read as an archive")
	}
	var big bytes.Buffer
	w := tar.NewWriter(&big)
	_ = w.WriteHeader(&tar.Header{Name: "huge", Typeflag: tar.TypeReg, Size: maxTotal + 1})
	if _, err := ReadTar(bytes.NewReader(big.Bytes())); !errors.Is(err, errTooBig) {
		t.Fatalf("got %v, want an archive past the bound refused", err)
	}
}
