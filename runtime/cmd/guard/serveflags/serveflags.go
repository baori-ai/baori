// Package serveflags reads the flags guard serve, guard wake and guard scale take into one set of options.
package serveflags

import (
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// The commands that read these flags, and the --wakes value that keeps time inside the guard.
const (
	Serve       = "serve"
	Wake        = "wake"
	Scale       = "scale"
	WakesInside = "inside"
)

// Options is what `guard serve`, `guard wake` or `guard scale` was told.
type Options struct {
	Addr        string
	Plans       string
	Entries     string
	Keys        string
	Connections string
	Tools       string
	Worker      string
	Mode        string
	AllowRemote bool
	View        string
	Samples     string
	Models      string
	ModelsLive  bool
	Spend       string
	Approvers   string
	Console     string
	Store       string
	StoreConfig string
	// RunFolders is the directory of the run folders; empty is runs/ beside the embedded store file.
	RunFolders string
	WaitCap    time.Duration
	Wakes      string
	Wake       string
	// Due is guard wake --due: fire every held wake that is due once, with no wake read.
	Due bool
	// TimeLeft is how long the invocation guard wake runs in has left, as its caller tells it; none on a server.
	TimeLeft time.Duration
	// Secrets is the folder of one file per secret read before the environment; BAORI_SECRETS_DIR when empty.
	Secrets string
	// PageSize caps every page a loop reads, a list in hand and a read tool with a page size field; zero caps none.
	PageSize int
	// Lanes is how a for each loop's lanes run: policy, in-order or shuffled (section 7, B17).
	Lanes string
	// SlicePolicy is the slice policy file of the runtime image; empty, or no such file, keeps the default pace.
	SlicePolicy string
	// Licences is the folder the store agents' licences are held in, one <agent>.json each (AF-D169);
	// BAORI_LICENCE_DIR when empty.
	Licences string
	// Dev is set only by baori dev: Momo's licence check allows it without a grant (licence.ModeDev).
	Dev bool
	// Agent and ScaleInput are guard scale's: the agent to run, and its scale/<agent>.json.
	Agent      string
	ScaleInput string
}

// Parse reads the flags of guard serve, or of guard wake, which takes the same flags and the wake, or of guard scale,
// which takes the same flags, the agent and its input.
func Parse(name string, args []string) (Options, error) {
	var options Options
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	bind(flags, &options)
	takes := "--wakes and --allow-remote"
	if name == Serve {
		takes = "--wakes, --allow-remote and --parent-pid"
	}
	if name == Wake {
		flags.StringVar(&options.Wake, "wake", "", "the wake as JSON, read from standard input when empty")
		flags.DurationVar(&options.TimeLeft, "time-left", 0, "how long this invocation has left, none when zero")
		flags.BoolVar(&options.Due, "due", false, "fire every held wake that is due once, under --wakes held")
		takes = "--wakes, --allow-remote, --wake, --time-left and --due"
	}
	if name == Scale {
		flags.StringVar(&options.Agent, "agent", "", "the agent the scale test runs")
		flags.StringVar(&options.ScaleInput, "input", "", "the agent's scale/<agent>.json")
		takes = "--wakes, --allow-remote, --agent and --input"
	}
	if err := flags.Parse(args); err != nil {
		return options, fmt.Errorf(
			"guard %s: %w, it takes --addr, --plans, --entries, --keys, --connections, --tools, --worker, --mode, --view, "+
				"--samples, --models, --models-live, --spend, --approvers, --console, --store, --store-config, --wait-cap, "+
				"--secrets, --page-size, --lanes, --slice-policy, --licences, --dev, %s",
			name, err, takes)
	}
	if flags.NArg() > 0 {
		return options, fmt.Errorf("guard %s takes no arguments, found %q", name, flags.Arg(0))
	}
	return options, nil
}

func bind(flags *flag.FlagSet, options *Options) {
	flags.StringVar(&options.Addr, "addr", "127.0.0.1:4317", "address to listen on")
	flags.StringVar(&options.Plans, "plans", ".baori/plans", "directory of compiled plans")
	flags.StringVar(&options.Entries, "entries", ".baori/entries.json", "the compiled ways in")
	flags.StringVar(&options.Keys, "keys", ".baori/keys.json", "the hashed api keys")
	flags.StringVar(&options.Connections, "connections", ".baori/connections.json", "the compiled connections")
	flags.StringVar(&options.Tools, "tools", ".baori/tools.json", "the compiled connector tools")
	flags.StringVar(&options.Worker, "worker", "http://127.0.0.1:4318", "address of the worker")
	flags.StringVar(&options.Mode, "mode", engine.ModeFakes, "fakes or live")
	flags.StringVar(&options.View, "view", "", "folder of the built view")
	flags.StringVar(&options.Samples, "samples", "", "folder of sample inputs, for development")
	flags.StringVar(&options.Models, "models", ".baori/models.json", "the compiled models")
	flags.BoolVar(&options.ModelsLive, "models-live", false, "call the models AI steps name, tools stay as the mode says")
	flags.StringVar(&options.Spend, "spend", ".baori/spend.jsonl",
		"the month spend file of a guard on --store memory with --models-live; a durable store keeps it in its tables")
	flags.StringVar(&options.Approvers, "approvers", ".baori/approvers.json", "who may answer from a channel")
	flags.StringVar(&options.Console, "console", "", "the console address a card's run page link opens")
	flags.StringVar(&options.Store, "store", embedded.DefaultPath, "the store file, or memory to keep nothing")
	flags.StringVar(&options.StoreConfig, "store-config", ".baori/store.json", "the compiled store choice")
	flags.StringVar(&options.RunFolders, "run-folders", "",
		"the directory of the run folders, runs/ beside the store file when empty")
	flags.BoolVar(&options.AllowRemote, "allow-remote", false, "allow listening on a non-loopback address")
	flags.DurationVar(&options.WaitCap, "wait-cap", entrywait.DefaultCap, "the longest a caller asking to wait waits")
	flags.StringVar(&options.Wakes, "wakes", WakesInside, "inside keeps time in the guard, eventbridge arms wakes outside")
	flags.StringVar(&options.Secrets, "secrets", "", "the folder of one file per secret, read before the environment")
	flags.IntVar(&options.PageSize, "page-size", 0, "the most items in one page a loop reads, none when zero")
	flags.StringVar(&options.Licences, "licences", "",
		"the folder of the store agents' licences, BAORI_LICENCE_DIR when empty")
	flags.BoolVar(&options.Dev, "dev", false, "baori dev only: Momo runs without a licence grant, never on a remote guard")
	flags.StringVar(&options.Lanes, "lanes", slice.LanesPolicy,
		"policy, in-order or shuffled: how each loops run their lanes")
	flags.StringVar(&options.SlicePolicy, "slice-policy", "",
		"the slice policy file of the runtime image, the default pace when empty or missing")
}
