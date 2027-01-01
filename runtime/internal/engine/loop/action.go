package loop

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// actionSize is how many bytes of the digest an action id keeps, as many as a minted operation id has.
const actionSize = 13

// Inside says a step path lies inside a loop: only a loop item puts a slash in a path, under <loop>/<item key>.
func Inside(path string) bool {
	return strings.Contains(path, "/")
}

// ActionID is the operation id of a write no approval bound: a digest of the run and the step path, which inside a
// loop holds the loop path, the item key and the inner step path (B6). A write that runs again after a crash meets its
// own operation, so the guard's exactly-once rules see the same action and never send it twice.
func ActionID(run, path string) string {
	sum := sha256.Sum256([]byte(run + "\x00" + path))
	return "op_" + hex.EncodeToString(sum[:actionSize])
}
