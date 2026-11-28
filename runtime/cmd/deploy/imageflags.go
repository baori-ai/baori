package main

import (
	"errors"
	"flag"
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
