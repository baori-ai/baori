package policyapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// Hold is what the chain verifier's break glass gives back: the warning every device of the previous policy gets, and
// the time production releases are refused until (72 hours on); staging is unaffected.
type Hold struct {
	Warning string
	Until   time.Time
}

// Glass is the chain verifier's break glass: it accepts a next policy that continues the current one (previous is its
// digest, sequence one more) signed by one new presence key, records it beside the policy history, and gives the
// hold; or chain.Refuse with the named C10 code. The next policy's signers are those that verified under its own keys.
type Glass func(current, next chain.Signed, now time.Time) (Hold, error)

// GlassOptions are what break glass on the server needs: the policy history, the chain verifier's break glass, the
// clock, the audit log (nil writes none) and where the warning is printed.
type GlassOptions struct {
	Store chain.PolicyStore
	Glass Glass
	Clock seams.Clock
	Audit *chain.AuditLog
	Out   io.Writer
}

// BreakGlass is the break glass a person runs on the server itself, never over a route: it reads the new policy and
// its bundle from local files, finds the signers under the new policy's own keys (the lost keys are gone), lets the
// chain verifier accept it, appends it, records it and prints the warning and the production hold.
func BreakGlass(ctx context.Context, opts GlassOptions, files Files) error {
	read, err := readFiles(ctx, files)
	if err != nil {
		return err
	}
	current, found, err := opts.Store.Current()
	if err != nil {
		return fmt.Errorf("reading the policy store: %w", err)
	}
	if !found {
		return errors.New("break glass continues a trust policy, and this server holds none yet; enrol it with the " +
			"install command first")
	}
	next, err := glassPolicy(read)
	if err != nil {
		return err
	}
	now := opts.Clock.Now()
	hold, err := opts.Glass(current, next, now)
	if err != nil {
		return err
	}
	if err := opts.Store.Append(next); err != nil {
		return fmt.Errorf("storing the break glass policy: %w", err)
	}
	if opts.Audit != nil {
		record := chain.AuditRecord{At: now, Event: chain.EventBreakGlass, KeyID: next.Signers[0], Digest: next.Digest}
		if err := opts.Audit.Record(record); err != nil {
			return err
		}
	}
	return printHold(opts.Out, hold)
}

func glassPolicy(read signedFiles) (chain.Signed, error) {
	checker, err := newChecker()
	if err != nil {
		return chain.Signed{}, err
	}
	policy, err := readPolicy(checker, read.payload)
	if err != nil {
		return chain.Signed{}, err
	}
	signers, err := signersUnder(policy, read.bundle)
	if err != nil {
		return chain.Signed{}, chain.Refuse("policy-break-glass-chain")
	}
	return chain.Signed{
		Digest: chain.DigestOf(read.payload), Payload: read.payload, Bundle: read.bundle, Signers: signers,
	}, nil
}

func printHold(out io.Writer, hold Hold) error {
	_, err := fmt.Fprintf(out, "break glass: the new trust policy is in force.\nbreak glass: %s\nbreak glass: production "+
		"releases are refused until %s; staging is unaffected.\n", hold.Warning, hold.Until.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("printing the break glass warning: %w", err)
	}
	return nil
}
