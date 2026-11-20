package egret

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
)

// Action is one entry of the closed list the connector may run. Anything else is refused and reported, never run.
type Action string

// The closed list of actions: pull a digest from an allowed registry, verify its signature against the customer key,
// start, stop or replace containers from a template in the connector, keep a previous version draining, write config
// and policy files in its own directory, run the health check, report. No shell, no free path, no free image.
const (
	ActionPull        Action = "pull"
	ActionVerifyImage Action = "verify-image"
	ActionStart       Action = "start"
	ActionStop        Action = "stop"
	ActionReplace     Action = "replace"
	ActionDrain       Action = "drain"
	ActionWriteConfig Action = "write-config"
	ActionWritePolicy Action = "write-policy"
	ActionHealth      Action = "health"
	ActionReport      Action = "report"
)

// The outcome codes a report carries. They are codes, never free text.
const (
	CodeApplied       = "applied"
	CodeActionRefused = "action-refused"
	CodeImageRefused  = "image-refused"
	CodeRegistryBad   = "registry-refused"
)

// Allowed returns the closed list in order, so a caller can see exactly what the connector may run.
func Allowed() []Action {
	return []Action{
		ActionPull, ActionVerifyImage, ActionStart, ActionStop, ActionReplace,
		ActionDrain, ActionWriteConfig, ActionWritePolicy, ActionHealth, ActionReport,
	}
}

// OnList says whether an action is on the closed list.
func (a Action) OnList() bool {
	for _, allowed := range Allowed() {
		if a == allowed {
			return true
		}
	}
	return false
}

// Report is the outcome of one action: which action, an outcome code, and nothing of what it carried.
type Report struct {
	Action Action `json:"action"`
	Code   string `json:"code"`
}

// Runner runs one on-list action over a desired state. The connector gives it only actions it has already checked are
// on the list; a test records what it was asked to run.
type Runner interface {
	Run(action Action, desired DesiredState) error
}

// Executor applies a desired state through the closed action list: the customer image key the image signature is
// checked against, the allowed registries, the connector's own directory, and the runner the on-list actions go to.
type Executor struct {
	ImageKey   *ecdsa.PublicKey
	Registries map[string]bool
	Dir        string
	Runner     Runner
}

// Apply runs the actions of a desired state in order and reports each. An action off the closed list is refused and
// reported and nothing after it runs. Pull from a registry not on the allow-list is refused. The image signature is
// verified against the customer key, and an unsigned or wrongly signed image is refused. Nothing off the list ever
// runs.
func (e Executor) Apply(desired DesiredState) []Report {
	var reports []Report
	for _, action := range desired.Actions {
		report, stop := e.step(action, desired)
		reports = append(reports, report)
		if stop {
			break
		}
	}
	return reports
}

func (e Executor) step(action Action, desired DesiredState) (Report, bool) {
	if !action.OnList() {
		return Report{Action: action, Code: CodeActionRefused}, true
	}
	if action == ActionPull && !e.Registries[desired.Registry] {
		return Report{Action: action, Code: CodeRegistryBad}, true
	}
	if action == ActionVerifyImage && !e.verifyImage(desired) {
		return Report{Action: action, Code: CodeImageRefused}, true
	}
	if err := e.Runner.Run(action, desired); err != nil {
		return Report{Action: action, Code: CodeActionRefused}, true
	}
	return Report{Action: action, Code: CodeApplied}, false
}

func (e Executor) verifyImage(desired DesiredState) bool {
	raw, err := base64.StdEncoding.DecodeString(desired.ImageSignature)
	if err != nil || len(raw) == 0 || e.ImageKey == nil {
		return false
	}
	digest := sha256.Sum256([]byte(desired.ImageDigest))
	return ecdsa.VerifyASN1(e.ImageKey, digest[:], raw)
}
