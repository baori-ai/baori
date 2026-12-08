package egret

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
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
	CodeActionOffList = "action-off-list"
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

// AuditRecord is one local, timestamped line of the audit: when a state-changing action ran or was refused, which
// action, and the outcome code. It stays on the server beyond the outcome codes sent to Egret.
type AuditRecord struct {
	At     time.Time
	Action Action
	Code   string
}

// AuditLog keeps the local audit record of every state-changing action.
type AuditLog interface {
	Record(AuditRecord)
}

// ReleaseImages names the image a release the release gate admitted may run: for an image target the desired image
// digest when the release lists it among its targets, for a source target the image the server builder made. A
// release the gate has not admitted gives false.
type ReleaseImages interface {
	ImageOf(desired DesiredState) (string, bool)
}

// Executor applies a desired state through the closed action list: the customer's cosign image key the image signature
// is checked against, the allowed registries, the connector's own directory, the runner the on-list actions go to, the
// clock the audit times by, and the local audit log every action is recorded in. Releases, when bound, is the trust
// policy's say over the image: the single image key check gives way to it. A zero ImageKey (no key id) refuses every
// verify-image.
type Executor struct {
	ImageKey   cryptojob.PublicKey
	Registries map[string]bool
	Dir        string
	Runner     Runner
	Clock      seams.Clock
	Audit      AuditLog
	Releases   ReleaseImages
}

// Apply runs the actions of a desired state in order and reports each. The whole list is checked first: an action off
// the closed list is refused and reported with action-off-list and no action of the document runs, so nothing is
// partly run. Pull from a registry not on the allow-list is refused. The image is verified through imagesig against
// the customer's cosign key on verify-image and again before every start or replace, whether or not the document lists
// verify-image, so an unsigned, wrong-key or tag-only image is refused before any container starts.
func (e Executor) Apply(desired DesiredState) []Report {
	for _, action := range desired.Actions {
		if !action.OnList() {
			report := Report{Action: action, Code: CodeActionOffList}
			e.record(report)
			return []Report{report}
		}
	}
	var reports []Report
	for _, action := range desired.Actions {
		report, stop := e.step(action, desired)
		e.record(report)
		reports = append(reports, report)
		if stop {
			break
		}
	}
	return reports
}

func (e Executor) record(report Report) {
	if e.Audit == nil {
		return
	}
	e.Audit.Record(AuditRecord{At: e.now(), Action: report.Action, Code: report.Code})
}

func (e Executor) now() time.Time {
	if e.Clock == nil {
		return time.Time{}
	}
	return e.Clock.Now()
}

func (e Executor) step(action Action, desired DesiredState) (Report, bool) {
	if action == ActionPull && !e.Registries[desired.Registry] {
		return Report{Action: action, Code: CodeRegistryBad}, true
	}
	run, ok := e.image(action, desired)
	if !ok {
		return Report{Action: action, Code: CodeImageRefused}, true
	}
	if err := e.Runner.Run(action, run); err != nil {
		return Report{Action: action, Code: CodeActionRefused}, true
	}
	return Report{Action: action, Code: CodeApplied}, false
}

// image checks the image of an action that needs one and gives the desired state the runner gets. With Releases bound
// the image is the one the admitted release may run, which for a source target is the image the server builder made;
// without it the image signature is checked against the customer's cosign key.
func (e Executor) image(action Action, desired DesiredState) (DesiredState, bool) {
	if !needsImage(action) {
		return desired, true
	}
	if e.Releases == nil {
		return desired, e.verifyImage(desired)
	}
	image, ok := e.Releases.ImageOf(desired)
	run := desired
	run.ImageDigest = image
	return run, ok
}

func needsImage(action Action) bool {
	return action == ActionVerifyImage || action == ActionStart || action == ActionReplace
}

func (e Executor) verifyImage(desired DesiredState) bool {
	payload, err := base64.StdEncoding.DecodeString(desired.ImagePayload)
	if err != nil {
		return false
	}
	signature := []byte(desired.ImageSignature)
	if e.ImageKey.ID == "" {
		return false
	}
	return imagesig.CheckImage(e.ImageKey, desired.Registry, desired.ImageDigest, payload, signature) == nil
}

// ContainerSpec is the fixed template a container is started, stopped or replaced from: the Baori compose project, the
// container name and its directory, all set in the connector, and the image digest Egret named. No free path, no free
// image and no shell reach the engine.
type ContainerSpec struct {
	Project string
	Name    string
	Dir     string
	Image   string
}

// ContainerEngine starts, stops and replaces containers of the Baori compose project. It is the seam the connector
// reaches the containers through, with no shell: a test records what it was asked to run.
type ContainerEngine interface {
	Start(ContainerSpec) error
	Stop(ContainerSpec) error
}

// ContainerRunner carries out the start, stop and replace actions inside the egret package behind the Runner seam. It
// reaches the containers through the engine with a fixed template, never a free path, a free image or a shell.
type ContainerRunner struct {
	Project string
	Name    string
	Dir     string
	Engine  ContainerEngine
}

// Run carries out one on-list action over a fixed template. Start and replace start the named container from the image
// digest, stop and drain stop it, write-config and write-policy write a fixed file in the connector's own directory,
// and the remaining on-list actions need no container. A digest carrying a path or a shell character is refused.
func (r ContainerRunner) Run(action Action, desired DesiredState) error {
	spec := ContainerSpec{Project: r.Project, Name: r.Name, Dir: r.Dir, Image: desired.ImageDigest}
	switch action {
	case ActionStart, ActionReplace:
		if !safeImage(desired.ImageDigest) {
			return ErrRefused
		}
		return r.Engine.Start(spec)
	case ActionStop, ActionDrain:
		return r.Engine.Stop(spec)
	case ActionWriteConfig:
		return r.write("config", desired.ConfigVersion)
	case ActionWritePolicy:
		return r.write("policy", desired.PolicyVersion)
	case ActionPull, ActionVerifyImage, ActionHealth, ActionReport:
		return nil
	default:
		return ErrRefused
	}
}

func (r ContainerRunner) write(name, version string) error {
	if !safeImage(version) {
		return ErrRefused
	}
	return os.WriteFile(filepath.Join(r.Dir, name), []byte(version), 0o600)
}

func safeImage(value string) bool {
	if value == "" || strings.ContainsAny(value, " \t\n/\\;&|$`") {
		return false
	}
	return !strings.Contains(value, "..")
}
