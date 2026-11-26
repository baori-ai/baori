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
// AI. It appends the next policy signed by one new presence key, writes the audit record, prints the warning for
// every device of the previous policy and holds production for 72 hours; staging is unaffected.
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
	parts := chainParts{chain: verifier, policies: store}
	opts := policyapi.GlassOptions{
		Store: store, Glass: parts.glass, Clock: run.clock, Audit: &chain.AuditLog{W: file}, Out: run.out,
	}
	return policyapi.BreakGlass(ctx, opts, policyapi.Files{Policy: run.args[0], Bundle: run.args[1]})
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
