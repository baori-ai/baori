// Command deploy is the exit path: it deploys a signed image to a target with the customer's own credentials, without
// Egret. It refuses before any change when no trusted key is given, the image is named by tag only, unsigned, signed
// with another key or its payload names another digest. There is no default trusted key. It prints one JSON line.
package main

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const (
	exitRefused = 2
	noFile      = ""
)

// Flags are the command's flags.
type Flags struct {
	Target, Image, Payload, Signature, Key string
	Environment, Company, Account, Region  string
	State, Project, Dir, Credentials       string
	Rollback, Estimate                     bool
	Lanes, Reserved, MemoryMB              int
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, defaults())
	stop()
	os.Exit(code)
}

func parse(args []string) (Flags, error) {
	f := Flags{}
	set := flag.NewFlagSet("deploy", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&f.Target, "target", "", "where to deploy: server or aws")
	set.StringVar(&f.Image, "image", "", "the image by digest, repository@sha256:<64 hex>")
	set.StringVar(&f.Payload, "payload", noFile, "the file holding the cosign simple-signing payload")
	set.StringVar(&f.Signature, "signature", noFile, "the file holding the payload's signature")
	set.StringVar(&f.Key, "key", noFile, "the customer's cosign public key file; there is no default")
	set.StringVar(&f.Environment, "environment", "production", "the environment's name")
	set.StringVar(&f.Company, "company", "", "the company's name")
	set.StringVar(&f.Account, "account", "", "the account the target lives in")
	set.StringVar(&f.Region, "region", "", "the region the target lives in")
	set.StringVar(&f.State, "state", ".baori/deploy/state.json", "where deploy keeps what it made")
	set.StringVar(&f.Project, "project", "baori", "the container project")
	set.StringVar(&f.Dir, "dir", ".", "the runtime's folder on the server")
	set.StringVar(&f.Credentials, "credentials", "", "where the customer's credentials are read from, never a value")
	set.BoolVar(&f.Rollback, "rollback", false, "move the front door back to the newest kept release")
	set.BoolVar(&f.Estimate, "estimate", false, "print the cost estimate only")
	set.IntVar(&f.Lanes, "lanes", 1, "lanes, for the estimate")
	set.IntVar(&f.Reserved, "reserved", 0, "reserved lanes, for the estimate")
	set.IntVar(&f.MemoryMB, "memory-mb", 1024, "memory per lane, for the estimate")
	if err := set.Parse(args); err != nil {
		return f, refuse(StepFlags, CodeBadFlag, "Run deploy --target server --image <repository@digest> "+
			"--payload <file> --signature <file> --key <public key file>.", err)
	}
	return f, nil
}

func readKey(path string) (*ecdsa.PublicKey, error) {
	if path == noFile {
		return nil, refuse(StepKey, CodeKeyUnset, "Give --key the public key beside your signing key; "+
			"deploy has no default key.", imagesig.ErrNoKey)
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, refuse(StepKey, CodeKeyUnreadable, "Check the --key path and that it is readable.",
			errors.New("the trusted key file could not be read"))
	}
	key, err := imagesig.ParseKey(data)
	if errors.Is(err, imagesig.ErrNoKey) {
		return nil, refuse(StepKey, CodeKeyUnset, "The --key file is empty: give your cosign public key.", err)
	}
	if err != nil {
		return nil, refuse(StepKey, CodeKeyUnreadable, "Give --key a cosign PEM public key.", err)
	}
	return key, nil
}

func readOptional(path string) []byte {
	if path == noFile {
		return nil
	}
	data, _ := os.ReadFile(filepath.Clean(path))
	return data
}

func checkImage(f Flags, key *ecdsa.PublicKey) (drivers.ImageRef, error) {
	repository, digest, err := imagesig.ParseRef(f.Image)
	if err != nil {
		return drivers.ImageRef{}, imageRefusal(err)
	}
	image := drivers.ImageRef{
		Repository: repository, Digest: digest, Payload: readOptional(f.Payload), Signature: readOptional(f.Signature),
	}
	if err := imagesig.CheckImage(key, repository, digest, image.Payload, image.Signature); err != nil {
		return drivers.ImageRef{}, imageRefusal(err)
	}
	return image, nil
}

func run(ctx context.Context, args []string, out, logs io.Writer, d Deps) int {
	result, err := deploy(ctx, args, d, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		return failed(out, err)
	}
	write(out, result)
	return 0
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
	key, err := readKey(f.Key)
	if err != nil {
		return Result{}, err
	}
	var image drivers.ImageRef
	if !f.Rollback && !f.Estimate {
		if image, err = checkImage(f, key); err != nil {
			return Result{}, err
		}
	}
	driver, environment, err := reach(ctx, target, Options{Flags: f, Key: key, Log: log, Engine: d.Engine})
	if err != nil {
		return Result{}, err
	}
	return act(ctx, f, driver, environment, image)
}
