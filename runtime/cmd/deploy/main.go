// Command deploy installs or updates the Baori runtime on a target with the customer's own credentials, without Egret.
// It installs only the images its runtime pin names, fetched by digest and checked with Baori's own release key, which
// is embedded beside the pin; any other digest is refused with deploy-pin-mismatch. The customer gives no key. It runs
// no release. On a new server it sets BAORI_TRUST_POLICY_DIGEST once, from --first-policy-digest; a rerun never
// changes it. It prints one JSON line. BAORI_DEPLOY_PIN_FILE and BAORI_DEPLOY_PIN_KEY_FILE replace the embedded pin
// and key only in a test build (a go test binary or the deploytest build tag); a shipped build ignores both. Either
// one prints a stderr line saying so and sets override in the JSON line.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"regexp"
	"syscall"
)

const exitRefused = 2

// Flags are the command's flags.
type Flags struct {
	Target, FirstPolicyDigest             string
	Environment, Company, Account, Region string
	State, Project, Dir, Credentials      string
	Estimate, Remove                      bool
	Lanes, Reserved, MemoryMB             int
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, defaults())
	stop()
	os.Exit(code)
}

const usage = "Run deploy --target server|aws --first-policy-digest sha256:<64 hex>."

var policyDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func parse(args []string) (Flags, error) {
	f := Flags{}
	set := flag.NewFlagSet("deploy", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&f.Target, "target", "", "where to deploy: server or aws")
	set.StringVar(&f.FirstPolicyDigest, "first-policy-digest", "", "the first trust policy's digest, sha256:<64 hex>")
	set.StringVar(&f.Environment, "environment", "production", "the environment's name")
	set.StringVar(&f.Company, "company", "", "the company's name")
	set.StringVar(&f.Account, "account", "", "the account the target lives in")
	set.StringVar(&f.Region, "region", "", "the region the target lives in")
	set.StringVar(&f.State, "state", ".baori/deploy/state.json", "where deploy keeps what it made")
	set.StringVar(&f.Project, "project", "baori", "the container project")
	set.StringVar(&f.Dir, "dir", ".", "the runtime's folder on the server")
	set.StringVar(&f.Credentials, "credentials", "", "where the customer's credentials are read from, never a value")
	set.BoolVar(&f.Estimate, "estimate", false, "print the cost estimate only")
	set.BoolVar(&f.Remove, "remove", false, "remove the --environment for good, keeping its data")
	set.IntVar(&f.Lanes, "lanes", 1, "lanes, for the estimate")
	set.IntVar(&f.Reserved, "reserved", 0, "reserved lanes, for the estimate")
	set.IntVar(&f.MemoryMB, "memory-mb", 1024, "memory per lane, for the estimate")
	if err := set.Parse(args); err != nil {
		return f, refuse(StepFlags, CodeBadFlag, usage, err)
	}
	if f.FirstPolicyDigest != "" && !policyDigest.MatchString(f.FirstPolicyDigest) {
		return f, refuse(StepFlags, CodeBadFlag, usage, errors.New("--first-policy-digest is not sha256:<64 hex>"))
	}
	return f, nil
}

func run(ctx context.Context, args []string, out, logs io.Writer, d Deps) int {
	override := overridden(d.Env)
	if override {
		_, _ = fmt.Fprintln(logs, overrideLine)
	}
	result, err := deploy(ctx, args, d, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		return failed(out, err, override)
	}
	result.Override = override
	write(out, result)
	return 0
}

// overrideLine is the one stderr line a deploy prints when a test-only setting replaces the embedded pin or key.
const overrideLine = "deploy: a test override is in effect: " + PinFileKey + " or " + PinKeyFileKey +
	" replaces the embedded runtime pin or release key. Unset both for a real deploy."

// overridden reports whether a test-only setting replaces the embedded pin or release key.
func overridden(env func(string) string) bool {
	return overrideOf(env, PinFileKey) != "" || overrideOf(env, PinKeyFileKey) != ""
}

func deploy(ctx context.Context, args []string, d Deps, log *slog.Logger) (Result, error) {
	f, err := parse(args)
	if err != nil {
		return Result{}, err
	}
	target, known := d.Targets[f.Target]
	if !known {
		return Result{}, refuse(StepFlags, CodeUnknownTarget, "Give --target server or --target aws.",
			errors.New("deploy has no target named "+f.Target))
	}
	if f.Remove {
		return remove(ctx, target, Options{Flags: f, Log: log, Engine: d.Engine, Env: d.Env})
	}
	if err := checkLambdaStore(f); err != nil {
		return Result{}, err
	}
	key, err := releaseKey(d.Env)
	if err != nil {
		return Result{}, err
	}
	o := Options{Flags: f, Key: key, Log: log, Engine: d.Engine, Env: d.Env}
	if f.Estimate {
		driver, environment, err := reach(ctx, target, o, f.Environment, nil)
		if err != nil {
			return Result{}, err
		}
		return estimateWith(ctx, f, driver, environment)
	}
	installs, err := pinned(f, d.Env, key)
	if err != nil {
		return Result{}, err
	}
	return install(ctx, target, o, installs)
}
