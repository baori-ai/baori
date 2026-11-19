package runfolder

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Batch is how many loop item results one working file holds, the loop's checkpoint batch (Q-B20-b).
const Batch = 500

// BigOutput is the size over which a step's output gets its own working file (Q-B20-b).
const BigOutput = 64 << 10

// Notes is the file the agent may keep in its run's folder; the guard never writes over it.
const Notes = "NOTES.md"

// sealedSuffix ends the name of a working file sealed under the run input key.
const sealedSuffix = ".sealed"

// Sealer seals a working file as run inputs are sealed, bound to the run and the file's name.
type Sealer interface {
	SealValue(value any, context []byte) (string, error)
}

// workItem is one result as a working file keeps it.
type workItem struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Output any    `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// working gives the run's working files by name and the file each step result lives in: the results of a loop's items
// in files of one batch each under the loop's folder, and a step output over BigOutput in its own file under its
// step's folder. Each is withheld of every secret, then sealed when a sealer is set.
func (x Indexer) working(runID string, steps []store.StepResult) (map[string][]byte, map[string]string, error) {
	files, at := map[string][]byte{}, map[string]string{}
	loops, order := map[string][]workItem{}, []string{}
	for _, step := range steps {
		item := workItem{Path: step.Path, Status: step.Status, Output: step.Output, Error: step.Error}
		top := topOf(step.Path)
		switch {
		case strings.Contains(step.Path, "/"):
			if _, seen := loops[top]; !seen {
				order = append(order, top)
			}
			loops[top] = append(loops[top], item)
		case outputSize(step) > BigOutput:
			name, err := x.put(files, runID, top+"/"+flat(step.Path)+".json", item)
			if err != nil {
				return nil, nil, err
			}
			at[step.Path] = name
		}
	}
	for _, top := range order {
		if err := x.batches(files, at, runID, top, loops[top]); err != nil {
			return nil, nil, err
		}
	}
	return files, at, nil
}

// batches puts a loop's item results in files of one batch each under the loop's folder.
func (x Indexer) batches(files map[string][]byte, at map[string]string, runID, top string, items []workItem) error {
	for first := 0; first < len(items); first += Batch {
		batch := items[first:min(first+Batch, len(items))]
		name, err := x.put(files, runID, fmt.Sprintf("%s/items-%05d.json", top, first/Batch+1), batch)
		if err != nil {
			return err
		}
		for _, item := range batch {
			at[item.Path] = name
		}
	}
	return nil
}

// put encodes a working file, withholds every secret value, and seals it when a sealer is set.
func (x Indexer) put(files map[string][]byte, runID, name string, value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("writing %s of run %s: %w", name, runID, err)
	}
	data = withhold(data, x.secrets())
	if x.Sealer == nil {
		files[name] = data
		return name, nil
	}
	name += sealedSuffix
	sealed, err := x.Sealer.SealValue(json.RawMessage(data), SealContext(runID, name))
	if err != nil {
		return "", fmt.Errorf("sealing %s of run %s: %w", name, runID, err)
	}
	files[name] = []byte(sealed)
	return name, nil
}

// SealContext binds a sealed working file to its run and its name, so it opens only where it was written.
func SealContext(runID, name string) []byte {
	return []byte("baori run folder\x00" + runID + "\x00" + name)
}

func (x Indexer) secrets() []string {
	if x.Secrets == nil {
		return nil
	}
	return x.Secrets()
}

func outputSize(step store.StepResult) int64 {
	if step.Output == nil {
		return 0
	}
	output, _ := json.Marshal(step.Output)
	return int64(len(output))
}

// topOf is the step a path belongs to: the part before its first dot or slash.
func topOf(path string) string {
	top, _, _ := strings.Cut(path, ".")
	top, _, _ = strings.Cut(top, "/")
	return top
}

// flat is a step path as one file name: every character a name refuses becomes a dash.
func flat(path string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\.:`, r) || r == 0 {
			return '-'
		}
		return r
	}, path)
}
