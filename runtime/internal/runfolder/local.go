package runfolder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
)

// Local is the run folders of one server: runs/<run-id>/ under its root directory. Every file is reached through an
// os.Root of the run's folder, so even a link planted inside it cannot lead outside.
type Local struct {
	// Root is the directory that holds the run folders, runs/ beside the embedded store file by default.
	Root string
}

func (l Local) open(run string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(path.Join(l.Root, run), 0o700); err != nil {
			return nil, fmt.Errorf("making the folder of run %s: %w", run, err)
		}
	}
	return os.OpenRoot(path.Join(l.Root, run))
}

// Put writes the file, making its step folders, through a temporary file it renames over the old one.
func (l Local) Put(_ context.Context, run, name string, data []byte) error {
	if err := Check(run, name); err != nil {
		return err
	}
	root, err := l.open(run, true)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if dir := path.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("making %s in run %s: %w", dir, run, err)
		}
	}
	temporary := name + ".part"
	if err := root.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("writing %s in run %s: %w", name, run, err)
	}
	return root.Rename(temporary, name)
}

// Get reads the file.
func (l Local) Get(_ context.Context, run, name string) ([]byte, error) {
	if err := Check(run, name); err != nil {
		return nil, err
	}
	root, err := l.open(run, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s of run %s: %w", name, run, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s of run %s: %w", name, run, ErrNotFound)
	}
	return data, err
}

// List walks the run's folder for its files, sorted.
func (l Local) List(_ context.Context, run string) ([]string, error) {
	if err := CheckRun(run); err != nil {
		return nil, err
	}
	root, err := l.open(run, false)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	found := []string{}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			found = append(found, name)
		}
		return err
	})
	slices.Sort(found)
	return found, err
}

// Remove removes the file through the run's folder; one not there is already removed.
func (l Local) Remove(_ context.Context, run, name string) error {
	if err := Check(run, name); err != nil {
		return err
	}
	root, err := l.open(run, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing %s of run %s: %w", name, run, err)
	}
	return nil
}

// RemoveRun removes the run's folder and everything in it.
func (l Local) RemoveRun(_ context.Context, run string) error {
	if err := CheckRun(run); err != nil {
		return err
	}
	return os.RemoveAll(path.Join(l.Root, run))
}
