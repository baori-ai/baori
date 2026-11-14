package spend

import (
	"errors"
	"os"
)

// FailWritesPartWay makes every later write of a book put the first half of its line on disk and then fail.
func FailWritesPartWay(b *Book) {
	b.shared.write = func(file *os.File, line []byte) error {
		_, _ = file.Write(line[:len(line)/2])
		return errors.New("the disk filled up part way")
	}
}
