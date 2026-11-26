package builder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The build records on the state volume: builds/<release hex>/build.json, one per release built.
const (
	buildsFolder = "builds"
	recordName   = "build.json"
	builtTag     = "built"
)

// legacyVolume is the scratch name a record written before scratches were removed with their build may hold.
var legacyVolume = regexp.MustCompile(`^baori-build-[0-9a-f]{16}$`)

// kept is what the build of a release left: its image and the source it was built from, and, in a record written
// before scratches were removed with their build, its scratch volume. It is written to the state volume when the
// build succeeds, so a restarted connector still removes what an earlier build left. The image is removed only by
// the release's own name, imageName, never by the id a record holds.
type kept struct {
	Image  string `json:"image"`
	Source string `json:"source,omitempty"`
	Volume string `json:"volume,omitempty"`
}

// imageName is the name every release's image carries: baori-release-<the first 32 hex digits of the release>. Two
// releases of one source share one image under two names, and the engine deletes the image once neither is left.
func imageName(release string) string {
	return "baori-release-" + strings.TrimPrefix(release, "sha256:")[:32]
}

// Open returns a builder over the host Docker socket that knows every build an earlier run of the connector
// recorded on the state volume. A builds folder the connector cannot write is an error naming the folder and the fix.
// A record that does not read, or whose image, source or scratch is not of the shape a build writes, is skipped: its
// image stays, which is all a lost record can cost.
func Open(options Options) (*Builder, error) {
	b := New(options)
	root := filepath.Join(b.cfg.StateDir, buildsFolder)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("the builds folder %s is not writable; make it writable for the connector or set "+
			"BAORI_CONNECTOR_DIR to a folder that is: %w", root, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("reading the builds folder %s: %w", root, err)
	}
	for _, entry := range entries {
		release := "sha256:" + entry.Name()
		data, err := os.ReadFile(filepath.Join(root, entry.Name(), recordName)) //nolint:gosec // under the state folder
		var record kept
		if err != nil || !digestShape.MatchString(release) || json.Unmarshal(data, &record) != nil || !record.valid() {
			continue
		}
		b.images[release] = record
	}
	return b, nil
}

// valid says whether a record holds what a build writes: an image id, a source digest or none, and a build scratch
// name or none.
func (k kept) valid() bool {
	return digestShape.MatchString(k.Image) && (k.Source == "" || digestShape.MatchString(k.Source)) &&
		(k.Volume == "" || legacyVolume.MatchString(k.Volume))
}

// recordDir is the folder of a release's build record.
func (b *Builder) recordDir(release string) string {
	return filepath.Join(b.cfg.StateDir, buildsFolder, strings.TrimPrefix(release, "sha256:"))
}

// keep writes the record of a release's build: to a temp file of its own beside it, then renamed into place, so a
// record is whole or absent even when two callers of one release write it at once. A later build of the same release
// replaces the record.
func (b *Builder) keep(release string, record kept) error {
	dir := b.recordDir(release)
	data, err := json.Marshal(record)
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	var temp *os.File
	if err == nil {
		temp, err = os.CreateTemp(dir, "."+recordName+"-*")
	}
	if err == nil {
		_, err = temp.Write(append(data, '\n'))
		err = errors.Join(err, temp.Close())
		defer func() { _ = os.Remove(temp.Name()) }()
	}
	if err == nil {
		err = os.Rename(temp.Name(), filepath.Join(dir, recordName))
	}
	if err != nil {
		return fmt.Errorf("the build record in %s could not be written; make the folder writable for the connector: %w",
			dir, err)
	}
	return nil
}

// adopt names the image a build made for one release, records it on the state volume and in memory, and gives the
// result for that release. Every release a build served is adopted, the one that started it and every one that
// joined it. A record that cannot be written takes the release's name off the image again, which deletes the image
// only when no other release or container uses it.
func (b *Builder) adopt(ctx context.Context, release, source, image string) error {
	if err := b.docker.TagImage(ctx, image, imageName(release), builtTag); err != nil {
		return failed(CodeFailed)
	}
	record := kept{Image: image, Source: source}
	if err := b.keep(release, record); err != nil {
		_ = b.docker.RemoveImage(context.WithoutCancel(ctx), imageName(release)+":"+builtTag)
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.images[release] = record
	b.latest[image] = release
	return nil
}

// RemoveBuild removes what the build of a release left: the release's name on its image, a scratch an older record
// names, and its record on the state volume. The engine deletes the image itself once no other release's name and
// no container uses it, and refuses while a container runs it: that refusal is an error and the record stays, so the
// next sweep tries again. A release this builder holds no build of, in memory or on the state volume, removes
// nothing: it fits sources.Builds, the seam the release retention sweep removes builds through.
func (b *Builder) RemoveBuild(ctx context.Context, releaseDigest string) error {
	b.mu.Lock()
	record, ok := b.images[releaseDigest]
	b.mu.Unlock()
	if !ok {
		return nil
	}
	if record.Volume != "" {
		if err := b.docker.RemoveVolume(ctx, record.Volume); err != nil {
			return err
		}
	}
	if err := b.docker.RemoveImage(ctx, imageName(releaseDigest)+":"+builtTag); err != nil {
		return err
	}
	b.forget(releaseDigest)
	if err := os.RemoveAll(b.recordDir(releaseDigest)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the build record of %s: %w", releaseDigest, err)
	}
	return nil
}

// forget drops the build of a release from memory.
func (b *Builder) forget(releaseDigest string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.images, releaseDigest)
	for testCopy, release := range b.copyOf {
		if release == releaseDigest {
			delete(b.copyOf, testCopy)
		}
	}
}
