package builder

import (
	"context"
	"maps"
	"slices"
)

// RemoveBuild removes what the build of a release left: its image and, when the image was never verified, its
// scratch volume. The image stays while another release this builder built still uses it, since two releases of the
// same source share one image. A release this builder holds no build of removes nothing: it fits sources.Builds, the
// seam the release retention sweep removes builds through.
func (b *Builder) RemoveBuild(ctx context.Context, releaseDigest string) error {
	b.mu.Lock()
	image, ok := b.images[releaseDigest]
	delete(b.images, releaseDigest)
	shared := slices.Contains(slices.Collect(maps.Values(b.images)), image)
	record, unverified := b.built[image]
	if ok && !shared {
		delete(b.built, image)
	}
	b.mu.Unlock()
	if !ok || shared {
		return nil
	}
	if unverified {
		if err := b.docker.RemoveVolume(ctx, record.volume); err != nil {
			return err
		}
	}
	return b.docker.RemoveImage(ctx, image)
}
