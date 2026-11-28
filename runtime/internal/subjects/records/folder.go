package records

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// Folder is a folder of record files, read with every folder below it. It is opened as a root, so nothing outside it
// is read, written or removed, and links are never followed. A folder that is not there holds nothing.
type Folder struct {
	// Dir is the folder.
	Dir string
	// Open gives a sealed file's plain bytes, such as a held message. A sealed file is one record and is removed whole
	// when it names the person, since it cannot be sealed again here. Nil reads the bytes as they are.
	Open func(raw []byte) ([]byte, error)
}

// Found is one file that holds records naming the person: its path under the folder, with forward slashes.
type Found struct {
	File string
}

// Show lists each file holding a record match names, never its content.
func (f Folder) Show(ctx context.Context, match Match) ([]Found, error) {
	var found []Found
	err := f.each(ctx, match, func(_ *os.Root, name string, _ []byte, removed int) error {
		if removed > 0 {
			found = append(found, Found{File: name})
		}
		return nil
	})
	return found, err
}

// Erase removes every record match names and says how many. A file left with no record is removed; a file with other
// records left is written again in place through a temporary file, so a reader never sees half.
func (f Folder) Erase(ctx context.Context, match Match) (int, error) {
	total := 0
	err := f.each(ctx, match, func(root *os.Root, name string, kept []byte, removed int) error {
		if removed == 0 {
			return nil
		}
		total += removed
		return keep(root, name, kept)
	})
	return total, err
}

// each calls do with every regular file under the folder: the bytes to keep and how many records match names. A
// sealed file is one record: it is kept whole or removed whole.
func (f Folder) each(ctx context.Context, match Match,
	do func(root *os.Root, name string, kept []byte, removed int) error,
) error {
	if f.Dir == "" {
		return nil
	}
	root, err := os.OpenRoot(f.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("the folder %s could not be opened: %w", f.Dir, err)
	}
	defer func() { _ = root.Close() }()
	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil || !entry.Type().IsRegular() {
			return errors.Join(err, ctx.Err())
		}
		kept, removed, err := f.erased(root, name, match)
		if err != nil {
			return err
		}
		return do(root, name, kept, removed)
	})
}

// erased gives the bytes a file keeps and how many records match names in it. A sealed file is one record.
func (f Folder) erased(root *os.Root, name string, match Match) ([]byte, int, error) {
	raw, err := root.ReadFile(name)
	if err != nil {
		return nil, 0, fmt.Errorf("a file under %s could not be read: %w", f.Dir, err)
	}
	if f.Open == nil {
		kept, removed, _ := Erase(raw, match)
		return kept, removed, nil
	}
	plain, err := f.Open(raw)
	if err != nil {
		return nil, 0, fmt.Errorf("a file under %s could not be opened: %w", f.Dir, err)
	}
	if _, removed, _ := Erase(plain, match); removed > 0 {
		return nil, 1, nil
	}
	return raw, 0, nil
}

// keep writes the kept bytes in place of a file, or removes it when nothing is kept.
func keep(root *os.Root, name string, kept []byte) error {
	if kept == nil {
		if err := root.Remove(name); err != nil {
			return fmt.Errorf("a file could not be removed: %w", err)
		}
		return nil
	}
	temp := path.Join(path.Dir(name), "."+path.Base(name)+".erase")
	if err := root.WriteFile(temp, kept, 0o600); err != nil {
		return fmt.Errorf("a file could not be written again: %w", err)
	}
	if err := root.Rename(temp, name); err != nil {
		_ = root.Remove(temp)
		return fmt.Errorf("a file could not be written again: %w", err)
	}
	return nil
}
