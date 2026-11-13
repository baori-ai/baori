//go:build !unix

package embedded

import (
	"fmt"
	"os"
	"path/filepath"
)

// lock opens the store's lock file. On a system without flock the file is opened only.
func lock(path string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Clean(path+".lock"), os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, fmt.Errorf("opening the lock of the store %s: %w", path, err)
	}
	return file, nil
}
