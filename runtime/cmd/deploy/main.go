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

// Flags are the command's flags. PrintPin, Push and Image are the agent image steps of --target aws, one per run:
// print the checked runtime pin, push a local agent image, or deploy a pushed and signed one.
type Flags struct {
	Target, FirstPolicyDigest             string
	Environment, Company, Account, Region string
	State, Project, Dir, Credentials      string
	Estimate, Remove                      bool
	Lanes, Reserved, MemoryMB             int
	// PrintPin prints the runtime pin, checked with Baori's release key, as Result.Pin, and changes nothing.
	PrintPin bool
	// Push is the local agent image to push to the customer's repository; the pushed repo@sha256 is Result.Pushed.
	Push string
	// Image is the pushed agent image to deploy, repository@sha256:<64 hex>, never a tag.
	Image string
	// ImagePayload, ImageSignature and ImageKey are files: the ImagePayload document signed for Image, the signature
	// cosign sign-blob made over its exact bytes, and the customer's PEM public key that checks it.
	ImagePayload, ImageSignature, ImageKey string
}

// ImagePayload is the cosign simple-signing document the customer signs for an agent image. Beside the repository
// and digest it binds the FROM proof: Optional[RuntimeDigestKey] is the digest of the pinned runtime the agent image
// was built FROM, which deploy holds equal to the pin its release key checked.
type ImagePayload struct {
	Critical struct {
		Identity struct {
			Reference string `json:"docker-reference"`
		} `json:"identity"`
		Image struct {
			Digest string `json:"docker-manifest-digest"`
		} `json:"image"`
		Type string `json:"type"`
	} `json:"critical"`
	Optional map[string]string `json:"optional"`
}

// RuntimeDigestKey is the key of ImagePayload.Optional that holds the pinned runtime digest, sha256:<64 hex>.
const RuntimeDigestKey = "baori.runtime-digest"

var agentImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._/:-]*@sha256:[0-9a-f]{64}$`)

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
	imageFlags(set, &f)
	if err := set.Parse(args); err != nil {
		return f, refuse(StepFlags, CodeBadFlag, usage, err)
	}
	if f.FirstPolicyDigest != "" && !policyDigest.MatchString(f.FirstPolicyDigest) {
		return f, refuse(StepFlags, CodeBadFlag, usage, errors.New("--first-policy-digest is not sha256:<64 hex>"))
	}
	return f, imageProblem(f)
}

func imageFlags(set *flag.FlagSet, f *Flags) {
	set.BoolVar(&f.PrintPin, "print-pin", false, "print the runtime pin checked with the release key, and stop")
	set.StringVar(&f.Push, "push", "", "the local agent image to push to the customer's repository")
	set.StringVar(&f.Image, "image", "", "the pushed agent image to deploy, repository@sha256:<64 hex>")
	set.StringVar(&f.ImagePayload, "image-payload", "", "the file holding the signed payload of --image")
	set.StringVar(&f.ImageSignature, "image-signature", "", "the file holding the signature of --image-payload")
	set.StringVar(&f.ImageKey, "image-key", "", "the file holding the customer's PEM public key")
}

const imageUsage = "Give one of --print-pin, --push <local image> or --image <repository@sha256:<64 hex>>, and " +
	"--image with --image-payload, --image-signature and --image-key."

// imageProblem refuses agent image flags that do not go together: more than one step, an image named by tag, or an
// image without its payload, signature and key, or those without the image.
func imageProblem(f Flags) error {
	steps := 0
	for _, given := range []bool{f.PrintPin, f.Push != "", f.Image != ""} {
		if given {
			steps++
		}
	}
	switch {
	case steps > 1:
		return refuse(StepFlags, CodeBadFlag, imageUsage, errors.New("more than one agent image step was given"))
	case f.Image != "" && !agentImage.MatchString(f.Image):
		return refuse(StepFlags, CodeBadFlag, imageUsage, errors.New("--image is not repository@sha256:<64 hex>"))
	case !imageFiles(f):
		return refuse(StepFlags, CodeBadFlag, imageUsage,
			errors.New("--image needs --image-payload, --image-signature and --image-key, and they need --image"))
	}
	return nil
}

// imageFiles says whether the payload, signature and key files are all given with --image, or none without it.
func imageFiles(f Flags) bool {
	given := 0
	for _, file := range []string{f.ImagePayload, f.ImageSignature, f.ImageKey} {
		if file != "" {
			given++
		}
	}
	if f.Image == "" {
		return given == 0
	}
	return given == 3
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
