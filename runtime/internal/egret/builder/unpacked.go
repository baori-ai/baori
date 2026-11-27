package builder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// unpackedName is the plain tar of the unpacked source that older builds left in their build record,
// builds/<release hex>/source.tar, for the "changed by the AI" diff. That diff is gone (EF-08), so a build keeps no
// plain copy of its source, and the old files are deleted.
const unpackedName = "source.tar"

// keepUnpacked keeps nothing: it deletes the plain source.tar any older build left behind, so none remains after an
// upgrade even when the connector did not sweep at start. It is best effort, as a build never fails on it.
func (b *Builder) keepUnpacked(_ context.Context, _ *sandboxRun, _ string) {
	_ = b.DropUnpacked()
}

// DropUnpacked deletes the plain source.tar of every build record. The connector calls it once at start, so an
// upgraded server holds no plain source for a diff. A file already gone is not an error.
func (b *Builder) DropUnpacked() error {
	found, err := filepath.Glob(filepath.Join(b.cfg.StateDir, buildsFolder, "*", unpackedName))
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range found {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
