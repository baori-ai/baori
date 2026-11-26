//go:build !unix

package policyfeed

import "os"

// ownedByUs cannot read a file's owner on a system without uids, so it refuses every file: the guard fails closed.
func ownedByUs(os.FileInfo) bool {
	return false
}
