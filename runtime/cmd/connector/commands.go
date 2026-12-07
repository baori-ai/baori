package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The local subcommands of the connector binary.
const (
	commandHealth     = "health"
	commandBreakGlass = "break-glass"
	commandProxy      = "builder-proxy"
	commandPasskey    = "passkey:code"
	// personFlag names the person passkey:code issues a code for.
	personFlag = "--person"
)

// errPasskeyUsage is the sentence a passkey:code run with the wrong arguments prints.
var errPasskeyUsage = errors.New("run connector passkey:code --person <person id> on this server, " +
	"with the person id from the trust policy")

// errBreakGlassUsage is the sentence a break glass run with the wrong arguments prints.
var errBreakGlassUsage = errors.New("run connector break-glass <policy file> <bundle file> on this server, " +
	"with the next trust policy and its Sigstore bundle signed by one new presence key")

// local is one local command run: its arguments after the command name, the environment, where it prints and the
// clock it reads.
type local struct {
	args  []string
	env   func(string) string
	out   io.Writer
	clock seams.Clock
}

// breakGlass runs break glass on this server from local files: never an HTTP route and never reachable through the
// AI. The keeper checks the next policy signed by one new presence key and appends it under the store's lock file,
// which the server's policy route takes too, and only then records the 72 hour production hold, the warning observed
// state carries and the audit record naming the new key; this prints the warning for every device of the previous
// policy. Staging is unaffected.
func breakGlass(ctx context.Context, run local) error {
	if len(run.args) != 2 {
		return errBreakGlassUsage
	}
	verifier, err := policy.New()
	if err != nil {
		return err
	}
	dir, err := folderOf(run.env)
	if err != nil {
		return err
	}
	store, err := policy.OpenStore(dir)
	if err != nil {
		return err
	}
	file, err := store.OpenAudit()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	keeper := &policy.Keeper{Chain: verifier, Store: store, Audit: &chain.AuditLog{W: file}, Clock: run.clock.Now}
	opts := policyapi.GlassOptions{Store: store, Glass: glassOf(keeper), Out: run.out}
	return policyapi.BreakGlass(ctx, opts, policyapi.Files{Policy: run.args[0], Bundle: run.args[1]})
}

// glassOf is the keeper's break glass as the break glass command calls it, with the warning for the old devices.
func glassOf(keeper *policy.Keeper) policyapi.Glass {
	return func(bundle []byte) (policyapi.Hold, error) {
		glass, err := keeper.Glass(bundle)
		if err != nil {
			return policyapi.Hold{}, err
		}
		return policyapi.Hold{Warning: warningOf(glass.Warned), Until: glass.BlockedUntil}, nil
	}
}

// builderProxy runs the build's egress proxy: the connector image on a build's internal network, letting the
// registry BAORI_BUILDER_REGISTRY names through and nothing else.
func builderProxy(ctx context.Context, run local) error {
	return builderProxyOn(ctx, run, egressproxy.ProxyPort)
}

// builderProxyOn is builderProxy listening on the port, so a test runs it on a free port whatever holds the proxy's
// own port on the machine.
func builderProxyOn(ctx context.Context, run local, port string) error {
	registry := run.env("BAORI_BUILDER_REGISTRY")
	if registry == "" {
		return fmt.Errorf("set BAORI_BUILDER_REGISTRY to the package registry host and port the build may reach")
	}
	return egressproxy.Serve(ctx, egressproxy.Settings{
		Address: net.JoinHostPort("", port), Registry: registry,
		Build: run.env("BAORI_BUILDER_BUILD"), Log: run.out,
	})
}

// passkeyCode prints a single-use enrol code for one person of the policy, good for ten minutes (FR-34). It runs on
// the server only, so a person proves they hold the server before their passkey is registered; only the code's sha256
// is kept on the state volume.
func passkeyCode(_ context.Context, run local) error {
	if len(run.args) != 2 || run.args[0] != personFlag {
		return errPasskeyUsage
	}
	dir, err := folderOf(run.env)
	if err != nil {
		return err
	}
	code, err := passkey.IssueCode(dir, run.args[1], run.clock.Now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(run.out, "Enrol code for %s: %s\nIt works once, for %d minutes, on /_baori/v1/passkeys/new.\n",
		run.args[1], code, int(passkey.CodeLife/time.Minute))
	return err
}
