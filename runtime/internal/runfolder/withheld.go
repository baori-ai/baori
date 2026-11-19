package runfolder

import (
	"bytes"
	"context"
	"encoding/json"
)

// Withheld is the mark a secret's value is replaced by before a file reaches the run's folder.
const Withheld = "[secret withheld]"

// Withholding is a run folder that never writes a secret: before each file is put, every value the secrets reader
// holds is replaced by Withheld, as it is and as JSON writes it inside a string, so neither INDEX.md nor a working
// file nor NOTES.md ever holds one (section 7, B20: secrets are never written to the folder).
type Withholding struct {
	Folder Folder
	// Secrets gives the values the secrets reader holds now; nil withholds nothing.
	Secrets func() []string
}

// Put writes the file with every secret value withheld.
func (w Withholding) Put(ctx context.Context, run, name string, data []byte) error {
	var values []string
	if w.Secrets != nil {
		values = w.Secrets()
	}
	return w.Folder.Put(ctx, run, name, withhold(data, values))
}

// Get reads the file as it was written.
func (w Withholding) Get(ctx context.Context, run, name string) ([]byte, error) {
	return w.Folder.Get(ctx, run, name)
}

// List gives the run's file names.
func (w Withholding) List(ctx context.Context, run string) ([]string, error) {
	return w.Folder.List(ctx, run)
}

// Remove removes one file of the run.
func (w Withholding) Remove(ctx context.Context, run, name string) error {
	return w.Folder.Remove(ctx, run, name)
}

// RemoveRun removes the run's folder.
func (w Withholding) RemoveRun(ctx context.Context, run string) error {
	return w.Folder.RemoveRun(ctx, run)
}

// withhold replaces every value in the data by Withheld, as it is and as JSON writes it inside a string.
func withhold(data []byte, values []string) []byte {
	mark := []byte(Withheld)
	for _, value := range values {
		if value == "" {
			continue
		}
		data = bytes.ReplaceAll(data, []byte(value), mark)
		quoted, _ := json.Marshal(value)
		if inner := quoted[1 : len(quoted)-1]; !bytes.Equal(inner, []byte(value)) {
			data = bytes.ReplaceAll(data, inner, mark)
		}
	}
	return data
}
