package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// The named codes a refusal or failure carries; baori deploy reads them.
const (
	CodeBadFlag       = "deploy-bad-flag"
	CodeUnknownTarget = "deploy-unknown-target"
	CodeKeyUnset      = "deploy-key-unset"
	CodeKeyUnreadable = "deploy-key-unreadable"
	CodeNoEngine      = "deploy-no-engine"
	CodeAccess        = "deploy-access-missing"
	CodeFailed        = "deploy-failed"
	// CodeOtherOwner refuses an environment that belongs to another project or application.
	CodeOtherOwner = "deploy-environment-other-owner"
	// CodeUnclaimed refuses an environment made before environments had an owner, until a person claims it once.
	CodeUnclaimed = "deploy-environment-unclaimed"
	// CodeConnector names a connector install that failed after the runtime was up.
	CodeConnector = "deploy-connector-failed"
	// CodeNothingKept refuses a rollback when the release record keeps no earlier release.
	CodeNothingKept = "deploy-nothing-kept"
	// CodeRecordUntrusted refuses a rollback whose release record does not verify.
	CodeRecordUntrusted = "deploy-record-untrusted"
	// CodeNotAdditive refuses a rollback past a run database migration that is not additive.
	CodeNotAdditive = "deploy-schema-not-additive"
)

// The steps a deploy goes through, named in every failure.
const (
	StepFlags = "read the flags"
	StepKey   = "read the release key"
	// StepConnector is the connector install beside the runtime.
	StepConnector = "install the connector"
	StepReach     = "reach the target"
	StepDeploy    = "deploy"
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
	Connector string   `json:"connector,omitempty"`
	Kept      []string `json:"kept,omitempty"`
	// KeptData is the data a removed environment kept: never deleted by deploy.
	KeptData []string `json:"kept_data,omitempty"`
	// Images are the images of the environment and what needs each, for --images.
	Images   []ImageOut   `json:"images,omitempty"`
	Estimate *EstimateOut `json:"estimate,omitempty"`
	// Override is true when a test-only setting replaced the embedded runtime pin or release key.
	Override bool `json:"override,omitempty"`
	// Pin is the runtime image --print-pin checked with the release key, repository@sha256:<64 hex>.
	Pin string `json:"pin,omitempty"`
	// Pushed is the agent image --push pushed, the customer's repository@sha256:<64 hex>.
	Pushed string `json:"pushed,omitempty"`
	// PinBundle is the release-signed runtime pin --print-pin checked: its image, payload and signature, the bundle a
	// release record keeps so a rollback can check the runtime it ran with again.
	PinBundle *PinnedImage `json:"pin_bundle,omitempty"`
}

func (r *Result) keep(data []drivers.Item) {
	for _, item := range data {
		r.KeptData = append(r.KeptData, item.ID)
	}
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
