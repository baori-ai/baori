package builder

import (
	"context"
	"fmt"
	"sync/atomic"
	"syscall"
	"time"
)

// scratchEvery is how often a running build's scratch volume is measured.
const scratchEvery = 5 * time.Second

// FreeBytes is how many bytes the volume holding dir has free for an unprivileged writer. The block size is signed
// on Linux and unsigned on macOS, so the conversion is checked by gosec on one of them alone.
func FreeBytes(dir string) (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return 0, fmt.Errorf("builder: reading the free space of %s: %w", dir, err)
	}
	return stat.Bavail * uint64(stat.Bsize), nil //nolint:gosec,nolintlint // a block size is never negative
}

// enoughDisk refuses a build with builder-disk-low when the state volume has less free than MinFree.
func (b *Builder) enoughDisk() error {
	free, err := b.free(b.cfg.StateDir)
	if err != nil {
		return err
	}
	if free < uint64(b.cfg.MinFree) { //nolint:gosec // MinFree is read as a positive size
		return failed(CodeDiskLow)
	}
	return nil
}

// watchScratch measures the build's scratch volume until ctx ends and calls stop once it holds more than Scratch,
// marking full. A measurement that fails is tried again at the next tick.
func (b *Builder) watchScratch(ctx context.Context, volume string, full *atomic.Bool, stop func()) {
	ticker := time.NewTicker(scratchEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			size, err := b.docker.VolumeSize(ctx, volume)
			if err == nil && size > b.cfg.Scratch {
				full.Store(true)
				stop()
				return
			}
		}
	}
}
