// Package samples serves the shadow sample runs of Egret 13.7: what a candidate change would have answered on
// recorded runs, kept as files by internal/shadow. They are served only through a single-use viewing link of purpose
// samples, bound to the viewer's person and passkey, every view logged, framed by BAORI_EGRET_ORIGIN alone, as the
// names page is. The samples are drawn inside the page; Egret's page code is told "shown" and nothing else. With no
// shadow report the page says no sample runs are ready yet.
package samples

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

// The bounds of what a samples page reads and shows: the newest Newest samples of at most MaxFile bytes each, each
// part cut at MaxText characters, out of at most Scan files.
const (
	Newest  = 20
	MaxFile = 256 << 10
	MaxText = 4000
	Scan    = 500
)

// The states a samples view ends on.
const (
	StateReady = "ready"
	StateNone  = "none"
)

// Options are what the samples page needs: everything the viewing link needs (the names page's Options), and Dir, the
// folder internal/shadow keeps its answers in (BAORI_SHADOW_DIR). An empty Dir is shadow mode off: the page says no
// sample runs are ready yet.
type Options struct {
	View viewlink.Options
	Dir  string
}

// Sample is one kept shadow answer as the page shows it: the agent, the run, when it ran and its input, the recorded
// answer and the shadow answer as text. A part longer than MaxText is cut, and Cut says so.
type Sample struct {
	Agent  string `json:"agent"`
	Run    string `json:"run"`
	At     string `json:"at"`
	Input  string `json:"input,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Cut    bool   `json:"cut,omitempty"`
}

// Answer is what a samples link opens: the state and the newest samples. It holds no person and no reach.
type Answer struct {
	Purpose     string            `json:"purpose"`
	Environment string            `json:"environment"`
	State       string            `json:"state"`
	Samples     []Sample          `json:"samples"`
	Words       map[string]string `json:"words"`
}

// words are the fixed words the page draws around a sample.
func words() map[string]string {
	return map[string]string{
		"input": "Input", "before": "Answer on record", "after": "Answer in shadow",
		"cut": "This sample is long. It is cut here.",
	}
}

// NewHandler serves the samples page on GET /_baori/v1/samples and its link on POST /_baori/v1/samples, each behind
// the per-caller limiter. The connector mounts it on chain.SamplesPagePattern and chain.SamplesPattern. It opens only
// a link of purpose samples.
func NewHandler(opts Options) http.Handler {
	return viewlink.NewPurposeHandler(opts.View, viewlink.Spec{
		Purpose: viewlink.PurposeSamples, PagePattern: chain.SamplesPagePattern, Route: chain.SamplesRoute(),
		Title: "See sample runs", Waiting: "Waiting for the link from Egret.", Kind: "samples",
		Script: pages.CompareScript, Style: pages.CompareStylePath, Sentences: viewlink.SamplesSentences(),
		Answer: opts.answer,
	})
}

// answer reads the kept samples. A folder that is not there, or holds none, is the state none.
func (o Options) answer(_ context.Context, link viewlink.Link, _ contract.TrustPolicy) (any, error) {
	out := Answer{
		Purpose: link.Purpose, Environment: link.Environment, State: StateNone, Samples: []Sample{},
		Words: words(),
	}
	kept := read(o.Dir)
	if len(kept) > 0 {
		out.State, out.Samples = StateReady, kept
	}
	return out, nil
}

// kept is one answer file of internal/shadow, as it writes it.
type kept struct {
	Agent  string          `json:"agent"`
	Run    string          `json:"run"`
	Input  json.RawMessage `json:"input"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
	At     time.Time       `json:"at"`
}

// read gives the newest samples of the folder, newest first. A file that does not read is left out. Nothing outside
// the folder is opened.
func read(dir string) []Sample {
	if dir == "" {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		return nil
	}
	var found []kept
	for _, entry := range entries[:min(len(entries), Scan)] {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if one, ok := open(root, entry.Name()); ok {
			found = append(found, one)
		}
	}
	slices.SortFunc(found, func(a, b kept) int { return b.At.Compare(a.At) })
	out := make([]Sample, 0, min(len(found), Newest))
	for _, one := range found[:min(len(found), Newest)] {
		out = append(out, sampleOf(one))
	}
	return out
}

// open reads one answer file of the folder, refusing a file over MaxFile and one that is not an answer.
func open(root *os.Root, name string) (kept, bool) {
	file, err := root.Open(name)
	if err != nil {
		return kept{}, false
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxFile {
		return kept{}, false
	}
	var one kept
	if json.NewDecoder(file).Decode(&one) != nil || one.Run == "" || one.At.IsZero() {
		return kept{}, false
	}
	return one, true
}

// sampleOf is a kept answer as text, each part cut at MaxText characters.
func sampleOf(one kept) Sample {
	out := Sample{Agent: one.Agent, Run: one.Run, At: one.At.UTC().Format(time.RFC3339)}
	var cut [3]bool
	out.Input, cut[0] = text(one.Input)
	out.Before, cut[1] = text(one.Before)
	out.After, cut[2] = text(one.After)
	out.Cut = cut[0] || cut[1] || cut[2]
	return out
}

// text is a JSON value as compact text, cut at MaxText characters, and whether it was cut.
func text(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	shown := string(raw)
	if utf8.RuneCountInString(shown) <= MaxText {
		return shown, false
	}
	runes := []rune(shown)
	return string(runes[:MaxText]), true
}
