package builder

import (
	"context"
	"fmt"
	"sync/atomic"
	"syscall"
	"time"
)

// scratchEvery is how often a running build's scratch volume is measured. The engine gives no size limit on a local
// volume that holds on every filesystem, so the cap is a watch: a build can pass it by what it writes in one interval
// and one measurement, which the free space floor on the engine's disk, checked before the build starts, covers.
const scratchEvery = time.Second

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
// with builder-scratch-full in stopped. It fails closed: a measurement the engine does not give stops the build with
// builder-failed, since a scratch it cannot measure is not under its cap. The builder's own measurements never
// overlap, so concurrent builds do not refuse each other's.
func (b *Builder) watchScratch(ctx context.Context, volume string, stopped *atomic.Pointer[string], stop func()) {
	ticker := time.NewTicker(scratchEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			size, err := b.measure(ctx, volume)
			if ctx.Err() != nil {
				return
			}
			if err != nil || size > b.cfg.Scratch {
				code := CodeScratchFull
				if err != nil {
					code = CodeFailed
				}
				stopped.Store(&code)
				stop()
				return
			}
		}
	}
}

// measure is the size of a scratch volume, one measurement of the builder's at a time.
func (b *Builder) measure(ctx context.Context, volume string) (int64, error) {
	b.measuring.Lock()
	defer b.measuring.Unlock()
	return b.docker.VolumeSize(ctx, volume)
}
