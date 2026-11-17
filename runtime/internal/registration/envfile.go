package registration

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// PreviousSuffix is the suffix of the env key that holds the secret a rotation replaced, as the webhook door reads it.
const PreviousSuffix = "_PREVIOUS"

// Keep writes a secret the vendor issued into the project's env file under its key. When the key already holds
// another value, that value moves to <key>_PREVIOUS, so deliveries the vendor still signs with it verify until the
// operator unsets it. The file is replaced whole, readable by its owner only, and no value is ever returned.
func Keep(path, key, value string) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(data) == 0 {
		lines = nil
	}
	old, at := lookup(lines, key)
	if old == value {
		return nil
	}
	lines = set(lines, key, value, at)
	if old != "" {
		_, place := lookup(lines, key+PreviousSuffix)
		lines = set(lines, key+PreviousSuffix, old, place)
		lines = without(lines, key+PreviousSuffix+"_UNTIL")
	}
	return replace(path, []byte(strings.Join(lines, "\n")+"\n"))
}

func lookup(lines []string, key string) (string, int) {
	for at, line := range lines {
		name, value, found := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if found && strings.TrimSpace(name) == key {
			return strings.Trim(strings.TrimSpace(value), `"'`), at
		}
	}
	return "", -1
}

// without drops a key's line, so an end date left from an earlier rotation never ends this one early.
func without(lines []string, key string) []string {
	if _, at := lookup(lines, key); at >= 0 {
		return append(lines[:at], lines[at+1:]...)
	}
	return lines
}

func set(lines []string, key, value string, at int) []string {
	line := key + "=" + value
	if at < 0 {
		return append(lines, line)
	}
	lines[at] = line
	return lines
}

// replace writes the whole file beside the old one, readable by its owner only, then moves it into place.
func replace(path string, data []byte) error {
	next := filepath.Clean(path + ".baori-next")
	if err := os.WriteFile(next, data, 0o600); err != nil { //nolint:gosec // the project env file connect was given
		return err
	}
	return os.Rename(next, path)
}
