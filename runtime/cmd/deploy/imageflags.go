package main

import (
	"context"
	"errors"
	"flag"
	"regexp"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

func imageFlags(set *flag.FlagSet, f *Flags) {
	set.BoolVar(&f.PrintPin, "print-pin", false, "print the runtime pin checked with the release key, and stop")
	set.StringVar(&f.Push, "push", "", "the local agent image to push to the customer's repository")
	set.StringVar(&f.Image, "image", "", "the pushed agent image to deploy, repository@sha256:<64 hex>")
	set.StringVar(&f.ImagePayload, "image-payload", "", "the file holding the signed payload of --image")
	set.StringVar(&f.ImageSignature, "image-signature", "", "the file holding the signature of --image-payload")
	set.StringVar(&f.ImageKey, "image-key", "", "the file holding the customer's PEM public key")
	set.BoolVar(&f.RollbackKept, "rollback-kept", false, "redeploy a kept release, with no build, push or sign")
	set.StringVar(&f.RollbackDigest, "rollback-digest", "", "the kept release to redeploy, sha256:<64 hex>")
	set.StringVar(&f.Root, "root", ".", "the project folder whose .baori/releases holds the release record")
}

const imageUsage = "Give one of --print-pin, --push <local image>, --image <repository@sha256:<64 hex>> or " +
	"--rollback-kept, --image with --image-payload, --image-signature and --image-key, and --rollback-kept with " +
	"--image-key."

// imageProblem refuses agent image flags that do not go together: more than one step, an image named by tag, an
// image without its payload, signature and key, those without the image, or a rollback without the customer's key.
func imageProblem(f Flags) error {
	switch {
	case steps(f) > 1:
		return refuse(StepFlags, CodeBadFlag, imageUsage, errors.New("more than one agent image step was given"))
	case f.Image != "" && !agentImage.MatchString(f.Image):
		return refuse(StepFlags, CodeBadFlag, imageUsage, errors.New("--image is not repository@sha256:<64 hex>"))
	case f.RollbackKept || f.RollbackDigest != "":
		return rollbackProblem(f)
	case !imageFiles(f):
		return refuse(StepFlags, CodeBadFlag, imageUsage,
			errors.New("--image needs --image-payload, --image-signature and --image-key, and they need --image"))
	}
	return nil
}

func steps(f Flags) int {
	given := 0
	for _, step := range []bool{f.PrintPin, f.Push != "", f.Image != "", f.RollbackKept} {
		if step {
			given++
		}
	}
	return given
}

// rollbackProblem refuses --rollback-digest without --rollback-kept or not sha256:<64 hex>, and --rollback-kept
// without the customer's key or with a payload or signature file.
func rollbackProblem(f Flags) error {
	if f.RollbackDigest != "" && (!f.RollbackKept || !policyDigest.MatchString(f.RollbackDigest)) {
		return refuse(StepFlags, CodeBadFlag, imageUsage,
			errors.New("--rollback-digest is sha256:<64 hex> and goes with --rollback-kept"))
	}
	if f.ImageKey == "" || f.ImagePayload != "" || f.ImageSignature != "" {
		return refuse(StepFlags, CodeBadFlag, imageUsage,
			errors.New("--rollback-kept needs the customer's own --image-key and no payload or signature file"))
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

var applicationName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func ownerFlags(set *flag.FlagSet, f *Flags) {
	set.StringVar(&f.Application, "application", "", "the application the environment belongs to, when a company has more")
	set.StringVar(&f.Owner, "owner", "", "the project the environment belongs to; --project unless given")
	set.BoolVar(&f.Claim, "claim-environment", false, "take an environment made before environments had an owner")
}

// ownerProblem refuses an application name no cloud takes in a tag, and a claim beside one: what is claimed is the
// environment that names no application.
func ownerProblem(f Flags) error {
	switch {
	case f.Application != "" && !applicationName.MatchString(f.Application):
		return refuse(StepFlags, CodeBadFlag, "Give --application a name of up to 63 lowercase letters, digits and "+
			"hyphens.", errors.New("--application is not a plain lowercase name"))
	case f.Application != "" && f.Claim:
		return refuse(StepFlags, CodeBadFlag, "Give --claim-environment without --application.",
			errors.New("--claim-environment takes the environment made with no application"))
	}
	return nil
}

func locationOf(f Flags) drivers.Location {
	return drivers.Location{Account: f.Account, Region: f.Region, Tags: map[string]string{"baori.company": f.Company}}
}

func environmentOf(f Flags, name string) drivers.Environment {
	return drivers.Environment{
		Name: name, Company: f.Company, Application: f.Application, Project: f.Owner, Claim: f.Claim,
	}
}

// checkOwner asks the driver whose the environment is, before the first write.
func checkOwner(ctx context.Context, driver drivers.Driver, f Flags, name string) error {
	checker, ok := driver.(drivers.OwnerChecker)
	if !ok {
		return nil
	}
	return ownerRefusal(checker.CheckOwner(ctx, locationOf(f), environmentOf(f, name)))
}

// ownerRefusal is the refusal of an attach that failed, with the flag that settles whose the environment is.
func ownerRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, drivers.ErrOtherOwner):
		return refuse(StepReach, CodeOtherOwner, "Give --application <name>: the application this environment belongs "+
			"to, or a new name for an environment of your own. Then run deploy again.", err)
	case errors.Is(err, drivers.ErrUnclaimed):
		return refuse(StepReach, CodeUnclaimed, "If this environment is yours, run the same command once with "+
			"--claim-environment. If it is not, give --application <name> for an environment of your own.", err)
	}
	return refuse(StepReach, CodeFailed, rerun, err)
}
