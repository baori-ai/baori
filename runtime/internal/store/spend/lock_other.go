//go:build !unix

package spend

import "os"

// lockFile holds no lock on a system without flock: one guard per spend record is then the rule.
func lockFile(*os.File) error {
	return nil
}

// unlockFile has nothing to let go.
func unlockFile(*os.File) error {
	return nil
}

// tryLockFile always succeeds where no lock is held, so every reservation left open settles on start.
func tryLockFile(*os.File) bool {
	return true
}
