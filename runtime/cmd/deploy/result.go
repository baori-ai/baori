package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The named codes a refusal or failure carries; baori deploy reads them.
const (
	CodeBadFlag        = "deploy-bad-flag"
	CodeUnknownTarget  = "deploy-unknown-target"
	CodeKeyUnset       = "deploy-key-unset"
	CodeKeyUnreadable  = "deploy-key-unreadable"
	CodeTagOnly        = "deploy-tag-only"
	CodeUnsigned       = "deploy-unsigned"
	CodeWrongKey       = "deploy-wrong-key"
	CodeDigestMismatch = "deploy-digest-mismatch"
	CodeTampered       = "deploy-tampered"
	// CodeSignatureUnreadable names a signature that is neither a cosign bundle nor an ECDSA signature.
	CodeSignatureUnreadable = "deploy-signature-unreadable"
	CodeNoEngine            = "deploy-no-engine"
	CodeAccess              = "deploy-access-missing"
	CodeFailed              = "deploy-failed"
)

// The steps a deploy goes through, named in every failure.
const (
	StepFlags  = "read the flags"
	StepKey    = "read the release key"
	StepImage  = "check the pinned image"
	StepReach  = "reach the target"
	StepDeploy = "deploy"
)

// Result is the one JSON line deploy prints: what it did, or the step that failed, its code and how to recover.
type Result struct {
	OK      bool   `json:"ok"`
	Step    string `json:"step"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	Recover string `json:"recover,omitempty"`
	Digest  string `json:"digest,omitempty"`
	// Connector is the connector digest installed beside the runtime on the server.
	Connector string       `json:"connector,omitempty"`
	Kept      []string     `json:"kept,omitempty"`
	Estimate  *EstimateOut `json:"estimate,omitempty"`
	// Override is true when a test-only setting replaced the embedded runtime pin or release key.
	Override bool `json:"override,omitempty"`
}

// EstimateOut is a cost estimate as printed: the label, and a line with the word estimate beside the number.
type EstimateOut struct {
	Label    string   `json:"label"`
	Currency string   `json:"currency"`
	Monthly  float64  `json:"monthly"`
	Basis    []string `json:"basis"`
	Line     string   `json:"line"`
}

// estimateOf is the estimate as deploy prints it: the line names the label, the figure to the cent and the first line
// of its basis, which says what prices it was worked out from (on AWS, the us-east-1 list prices, whatever the region).
func estimateOf(e drivers.Estimate) *EstimateOut {
	priced := ""
	if len(e.Basis) > 0 {
		priced = "; " + e.Basis[0]
	}
	return &EstimateOut{
		Label: e.Label, Currency: e.Currency, Monthly: e.Monthly, Basis: e.Basis,
		Line: fmt.Sprintf("%s: %.2f %s a month%s (%s)", e.Label, e.Monthly, e.Currency, priced, e.Label),
	}
}

// refusal is a failure with its step, code and recovery.
type refusal struct {
	step, code, recovery string
	err                  error
}

func (r *refusal) Error() string { return r.err.Error() }

func refuse(step, code, recovery string, err error) *refusal {
	return &refusal{step: step, code: code, recovery: recovery, err: err}
}

const resign = "Update Baori to a version whose runtime pin carries a good signature, then run baori deploy again."

func imageRefusal(err error) *refusal {
	codes := []struct {
		is       error
		code     string
		recovery string
	}{
		{imagesig.ErrTagOnly, CodeTagOnly, resign},
		{imagesig.ErrUnsigned, CodeUnsigned, resign},
		{imagesig.ErrWrongKey, CodeWrongKey, "Update Baori: this build's runtime pin is not signed with Baori's " +
			"release key."},
		{imagesig.ErrDigestMismatch, CodeDigestMismatch, resign},
		{imagesig.ErrSignatureUnreadable, CodeSignatureUnreadable, resign},
	}
	for _, c := range codes {
		if errors.Is(err, c.is) {
			return refuse(StepImage, c.code, c.recovery, err)
		}
	}
	return refuse(StepImage, CodeTampered, resign, err)
}

func write(out io.Writer, r Result) {
	data, _ := json.Marshal(r)
	_, _ = fmt.Fprintln(out, string(data))
}

func failed(out io.Writer, err error, override bool) int {
	var r *refusal
	if !errors.As(err, &r) {
		r = refuse(StepDeploy, CodeFailed, "Run the same command again: a rerun is safe.", err)
	}
	write(out, Result{Step: r.step, Code: r.code, Message: r.err.Error(), Recover: r.recovery, Override: override})
	return exitRefused
}
