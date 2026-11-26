//go:build !unix

package chain

import "os"

// lockFile holds no lock on a system without flock: one connector process per state volume is then the rule.
func lockFile(*os.File) error {
	return nil
}
