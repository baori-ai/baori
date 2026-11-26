package policyapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Hold is what the chain verifier's break glass gives back: the warning every device of the previous policy gets, and
// the time production releases are refused until (72 hours on); staging is unaffected.
type Hold struct {
	Warning string
	Until   time.Time
}

// Glass is the chain verifier's break glass over the exact bytes of the policy's Sigstore bundle: it accepts a next
// policy that continues the current one (previous is its digest, sequence one more) signed by one new presence key,
// appends it under the store's lock, and only then records the hold, the audit record naming that new key and the
// warning observed state carries; or it refuses with the named C10 code and records nothing. policy.Keeper.Glass is
// the one the connector binds.
type Glass func(bundle []byte) (Hold, error)

// GlassOptions are what break glass on the server needs: the policy history, the chain verifier's break glass and
// where the warning is printed.
type GlassOptions struct {
	Store chain.PolicyStore
	Glass Glass
	Out   io.Writer
}

// BreakGlass is the break glass a person runs on the server itself, never over a route: it reads the new policy and
// its bundle from local files, lets the chain verifier check, append and record it, and prints the warning and the
// production hold. Nothing is recorded for a policy that was not stored.
func BreakGlass(ctx context.Context, opts GlassOptions, files Files) error {
	read, err := readFiles(ctx, files)
	if err != nil {
		return err
	}
	_, found, err := opts.Store.Current()
	if err != nil {
		return fmt.Errorf("reading the policy store: %w", err)
	}
	if !found {
		return errors.New("break glass continues a trust policy, and this server holds none yet; enrol it with the " +
			"install command first")
	}
	hold, err := opts.Glass(read.bundle)
	if err != nil {
		return err
	}
	return printHold(opts.Out, hold)
}

func printHold(out io.Writer, hold Hold) error {
	_, err := fmt.Fprintf(out, "break glass: the new trust policy is in force.\nbreak glass: %s\nbreak glass: production "+
		"releases are refused until %s; staging is unaffected.\n", hold.Warning, hold.Until.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("printing the break glass warning: %w", err)
	}
	return nil
}
