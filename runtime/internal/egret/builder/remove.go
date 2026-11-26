package builder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The build records on the state volume: builds/<release hex>/build.json, one per release built.
const (
	buildsFolder = "builds"
	recordName   = "build.json"
)

// kept is what the build of a release left: its image and its scratch volume. It is written to the state volume
// when the build succeeds, so a restarted connector still removes what an earlier build left.
type kept struct {
	Image  string `json:"image"`
	Volume string `json:"volume"`
}

// Open returns a builder over the host Docker socket that knows every build an earlier run of the connector
// recorded on the state volume. A builds folder the connector cannot write is an error naming the folder and the fix.
// A record that does not read is skipped: its image stays, which is all a lost record can cost.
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
		if err != nil || !digestShape.MatchString(release) || json.Unmarshal(data, &record) != nil ||
			record.Image == "" || !strings.HasPrefix(record.Volume, "baori-build-") {
			continue
		}
		b.images[release] = record
	}
	return b, nil
}

// recordDir is the folder of a release's build record.
func (b *Builder) recordDir(release string) string {
	return filepath.Join(b.cfg.StateDir, buildsFolder, strings.TrimPrefix(release, "sha256:"))
}

// keep writes the record of a release's build: to a temp file beside it, then renamed into place, so a record is
// whole or absent. Builds of one release are joined, so one temp name is enough. A later build of the same release
// replaces the record.
func (b *Builder) keep(release string, record kept) error {
	dir := b.recordDir(release)
	data, err := json.Marshal(record)
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	temp := filepath.Join(dir, "."+recordName)
	if err == nil {
		err = os.WriteFile(temp, append(data, '\n'), 0o600)
	}
	if err == nil {
		err = os.Rename(temp, filepath.Join(dir, recordName))
	}
	if err != nil {
		return fmt.Errorf("the build record in %s could not be written; make the folder writable for the connector: %w",
			dir, err)
	}
	return nil
}

// RemoveBuild removes what the build of a release left: its image, its scratch volume (a scratch already removed
// is not an error) and its record on the state volume. The image stays while another release this builder built
// still uses it, since two releases of the same source share one image. A release this builder holds no build of,
// in memory or on the state volume, removes nothing: it fits sources.Builds, the seam the release retention sweep
// removes builds through.
func (b *Builder) RemoveBuild(ctx context.Context, releaseDigest string) error {
	record, ok, shared := b.forget(releaseDigest)
	if !ok {
		return nil
	}
	if !shared {
		if err := b.docker.RemoveVolume(ctx, record.Volume); err != nil {
			return err
		}
		if err := b.docker.RemoveImage(ctx, record.Image); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(b.recordDir(releaseDigest)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the build record of %s: %w", releaseDigest, err)
	}
	return nil
}

// forget drops the build of a release from memory and gives what it left, whether there was one, and whether another
// release still uses its image.
func (b *Builder) forget(releaseDigest string) (kept, bool, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	record, ok := b.images[releaseDigest]
	delete(b.images, releaseDigest)
	shared := false
	for _, other := range b.images {
		shared = shared || other.Image == record.Image
	}
	if ok && !shared {
		delete(b.built, record.Image)
	}
	return record, ok, shared
}
