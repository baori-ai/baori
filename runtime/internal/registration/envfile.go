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

// ErrUnkeepable refuses a secret an env file line cannot hold as it is, so nothing is written.
var ErrUnkeepable = errors.New("the vendor issued a signing secret holding a line break, a NUL or every kind of " +
	"quote, which one env file line cannot hold, so nothing was written")

// Keep writes a secret the vendor issued into the project's env file under its key. When the key already holds
// another value, that value moves to <key>_PREVIOUS, so deliveries the vendor still signs with it verify until the
// operator unsets it. A value is written so the project's env reader, node's parseEnv, reads it back unchanged; one
// it cannot hold is refused. The file is replaced whole, readable by its owner only, and no value is ever returned.
func Keep(path, key, value string) error {
	text, err := written(value)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(data) == 0 {
		lines = nil
	}
	old, raw, at := lookup(lines, key)
	if old == value {
		return nil
	}
	lines = set(lines, key, text, at)
	if old != "" {
		if again, err := written(old); err == nil {
			raw = again
		}
		_, _, place := lookup(lines, key+PreviousSuffix)
		lines = set(lines, key+PreviousSuffix, raw, place)
		lines = without(lines, key+PreviousSuffix+"_UNTIL")
	}
	return replace(path, []byte(strings.Join(lines, "\n")+"\n"))
}

// plain is what a value may hold to be written bare: parseEnv trims a bare value and ends it at a #.
const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-.:/+=@%,~"

// written is a value as parseEnv reads it back: bare when plain, else inside the first quote it does not hold. A single
// or back quote keeps everything inside as it is; a double quote turns \n into a line break, so it holds none.
func written(value string) (string, error) {
	if strings.ContainsAny(value, "\n\r\x00") {
		return "", ErrUnkeepable
	}
	if value != "" && strings.Trim(value, plain) == "" {
		return value, nil
	}
	for _, quote := range []string{"'", "`", `"`} {
		if !strings.Contains(value, quote) && (quote != `"` || !strings.Contains(value, `\n`)) {
			return quote + value + quote, nil
		}
	}
	return "", ErrUnkeepable
}

// lookup gives a key's value, the text it is written as, and its line.
func lookup(lines []string, key string) (string, string, int) {
	for at, line := range lines {
		name, value, found := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if found && strings.TrimSpace(name) == key {
			return unquoted(strings.TrimSpace(value)), strings.TrimSpace(value), at
		}
	}
	return "", "", -1
}

// unquoted is a value without the one pair of quotes around it.
func unquoted(value string) string {
	if len(value) >= 2 && value[0] == value[len(value)-1] && strings.ContainsRune("'\"`", rune(value[0])) {
		return value[1 : len(value)-1]
	}
	return value
}

// without drops a key's line, so an end date left from an earlier rotation never ends this one early.
func without(lines []string, key string) []string {
	if _, _, at := lookup(lines, key); at >= 0 {
		return append(lines[:at], lines[at+1:]...)
	}
	return lines
}

// set writes a key's line with its value's text as written.
func set(lines []string, key, text string, at int) []string {
	line := key + "=" + text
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
