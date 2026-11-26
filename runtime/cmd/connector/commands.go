package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/baori-ai/baori/runtime/internal/egret/builder"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The local subcommands of the connector binary.
const (
	commandHealth     = "health"
	commandBreakGlass = "break-glass"
	commandProxy      = "builder-proxy"
)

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
	store, err := policy.OpenStore(dirOf(run.env))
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
	registry := run.env("BAORI_BUILDER_REGISTRY")
	if registry == "" {
		return fmt.Errorf("set BAORI_BUILDER_REGISTRY to the package registry host and port the build may reach")
	}
	return builder.ServeProxy(ctx, net.JoinHostPort("", builder.ProxyPort), registry, run.out)
}
