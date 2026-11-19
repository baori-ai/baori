package secrets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Source is one place a secret is looked for by name. Read says false when the place does not hold the name, and
// fails when it holds it but it cannot be read. No error carries the value.
type Source interface {
	// Where names the place in a sentence, never a value.
	Where(name string) string
	Read(name string) (string, bool, error)
}

// Env is the guard's environment as a source: a name set to nothing is not held.
type Env func(string) string

// Where names the environment variable.
func (e Env) Where(name string) string {
	return "the environment variable " + name
}

// Read gives the variable's value.
func (e Env) Read(name string) (string, bool, error) {
	value := e(name)
	return value, value != "", nil
}

// Dir is a folder with one file per secret, named as the environment names it: --secrets <dir> or BAORI_SECRETS_DIR.
// A file holds the value alone; the surrounding white space is dropped.
type Dir string

// Where names the file a secret is read from.
func (d Dir) Where(name string) string {
	return "the file " + filepath.Join(string(d), name)
}

// Read gives the file's value. A name the pattern refuses never reaches here, so no file outside the folder opens.
// A file that is empty or cannot be read is held but fails, so a broken file never falls back to the environment.
func (d Dir) Read(name string) (string, bool, error) {
	data, err := os.ReadFile(filepath.Join(string(d), name)) //nolint:gosec // the name pattern keeps it in the folder
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", true, fmt.Errorf("%s cannot be read: %w", d.Where(name), errors.Unwrap(err))
	}
	value := strings.TrimSpace(string(data))
	if value == "" {
		return "", true, fmt.Errorf("%s is empty", d.Where(name))
	}
	return value, true, nil
}
