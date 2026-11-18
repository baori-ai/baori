// Package command is `guard controls`: Pause, Stop and Emergency stop from the guard command line, on the same
// /api/controls API the Console calls, so a control works with Egret unreachable from either.
package command

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// DefaultAddr is the address `guard serve` listens on by default.
const DefaultAddr = "127.0.0.1:4317"

// Streams is what the command reads and writes: the confirmation answer, what it prints, the environment and the
// client it calls the guard with.
type Streams struct {
	In     io.Reader
	Out    io.Writer
	Env    func(string) string
	Client *http.Client
}

// actions gives the API action of each subcommand.
func actions() map[string]string {
	return map[string]string{
		"pause": store.ControlPause, "unpause": store.ControlUnpause, "stop": store.ControlStop,
		"emergency-stop": store.ControlEmergencyStop, "undo-stop": store.ControlUndoStop,
		"undo-emergency-stop": store.ControlUndoEmergencyStop,
		"release":             "held/" + store.ControlRelease, "cancel": "held/" + store.ControlCancel,
	}
}

// confirmed names the controls that ask to confirm before they apply.
func confirmed() map[string]bool {
	return map[string]bool{store.ControlStop: true, store.ControlEmergencyStop: true}
}

// usage is the sentence a missing or unknown subcommand gets.
const usage = "guard controls: name one of status, pause, unpause, stop, emergency-stop, undo-stop, " +
	"undo-emergency-stop, release or cancel"

type options struct {
	url    string
	addr   string
	keyEnv string
	reason string
	runs   string
	yes    bool
}

// key gives the operator key: from the environment key --key-env names, never a flag, or the dev key of a guard on
// fakes when none is named, as `guard store sign-in` does.
func (o options) key(env func(string) string) string {
	if o.keyEnv == "" {
		return keys.DevKey
	}
	return env(o.keyEnv)
}

// base gives the guard's address: --url, or --addr over http.
func (o options) base() string {
	if o.url == "" {
		return "http://" + o.addr
	}
	return strings.TrimRight(o.url, "/")
}

// Run runs one `guard controls` subcommand against a guard and gives the guard's sentence as an error on a refusal.
func Run(ctx context.Context, args []string, streams Streams) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	sub := args[0]
	action, known := actions()[sub]
	if !known && sub != "status" {
		return fmt.Errorf("%s, not %q", usage, sub)
	}
	var given options
	flags := flag.NewFlagSet("guard controls "+sub, flag.ContinueOnError)
	flags.SetOutput(streams.Out)
	flags.StringVar(&given.url, "url", "", "the running guard's address")
	flags.StringVar(&given.addr, "addr", DefaultAddr, "the guard's address, when no --url is given")
	flags.StringVar(&given.keyEnv, "key-env", "", "the environment key holding an operator key for that guard")
	flags.StringVar(&given.reason, "reason", "", "the reason, plain text, at most 500 characters")
	flags.StringVar(&given.runs, "runs", "", "the held runs to release or cancel, comma separated; none is every one")
	flags.BoolVar(&given.yes, "yes", false, "apply Stop or Emergency stop without asking to confirm")
	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("guard controls %s: %w", sub, err)
	}
	c := caller{base: given.base(), key: given.key(streams.Env), client: streams.Client, ctx: ctx}
	read, err := c.read()
	if err != nil {
		return err
	}
	if sub == "status" {
		printState(streams.Out, read)
		return nil
	}
	return apply(c, streams, read, request{action: action, given: given})
}

type request struct {
	action string
	given  options
}

func apply(c caller, streams Streams, read answer, req request) error {
	if row, found := read.row(req.action); found {
		printRow(streams.Out, read.Table, row)
	}
	if confirmed()[req.action] && !req.given.yes && !confirm(streams, read.name(req.action)) {
		return fmt.Errorf("guard controls: %s was not confirmed, so nothing was applied", read.name(req.action))
	}
	after, err := c.post(req.action, body{
		Reason: req.given.reason, Revision: &read.State.Revision, Runs: runsOf(req.given.runs),
	})
	if err != nil {
		return err
	}
	printState(streams.Out, answer{State: after.State, Table: read.Table})
	return nil
}

func confirm(streams Streams, name string) bool {
	_, _ = fmt.Fprintf(streams.Out, "Apply %s? Type yes to confirm: ", name)
	line, _ := bufio.NewReader(streams.In).ReadString('\n')
	return strings.TrimSpace(strings.ToLower(line)) == "yes"
}

func runsOf(list string) []string {
	runs := []string{}
	for run := range strings.SplitSeq(list, ",") {
		if trimmed := strings.TrimSpace(run); trimmed != "" {
			runs = append(runs, trimmed)
		}
	}
	return runs
}
