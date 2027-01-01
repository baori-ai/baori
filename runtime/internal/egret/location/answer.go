package location

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The resource kinds an answer names (location-upload.json Resource.kind).
const (
	KindLocation        = "location"
	KindExecutionRole   = "execution-role"
	KindRunDatabase     = "run-database"
	KindFrontDesk       = "front-desk"
	KindBucket          = "bucket"
	KindSecretsPath     = "secrets-path"
	KindFrontDoor       = "front-door"
	KindQueue           = "queue"
	KindDeadLetterQueue = "dead-letter-queue"
	KindSchedulerGroup  = "scheduler-group"
	KindLogGroup        = "log-group"
)

// maxResources is the most resources one answer names.
const maxResources = 64

// resourceName is the shape of a resource name: letters, digits, dot, underscore, slash and dash. It holds no colon,
// so an ARN, a URL or any address that may carry a value never passes.
var resourceName = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,256}$`)

// Resource is one resource an answer names, by kind and name.
type Resource struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Namer gives the names of the resources a driver made or found for an attached environment. The connector binds
// the one of its driver; it must give names only, never an ARN, a key or a value. The answer drops anything else.
type Namer func(location drivers.LocationRef, environment drivers.EnvironmentRef) []Resource

// Answer is the body of an allowed call (location-upload.json LocationAnswer): resource names only.
type Answer struct {
	Location    string     `json:"location"`
	Environment string     `json:"environment,omitempty"`
	Resources   []Resource `json:"resources"`
}

// kinds lists every kind an answer may name.
func kinds() []string {
	return []string{
		KindLocation, KindExecutionRole, KindRunDatabase, KindFrontDesk, KindBucket, KindSecretsPath, KindFrontDoor,
		KindQueue, KindDeadLetterQueue, KindSchedulerGroup, KindLogGroup,
	}
}

// answerOf is the answer of a call: the location always, and for an attach the names the driver's namer gives, the
// environment's own secrets path among them. A resource of an unknown kind, a name that is not a plain name (an ARN or
// any value with a colon among them), and a repeat are dropped, so nothing but a name ever leaves.
func answerOf(location, environment string, names []Resource) Answer {
	answer := Answer{Location: location, Environment: environment, Resources: []Resource{}}
	answer.Resources = keep(answer.Resources, Resource{Kind: KindLocation, Name: location})
	for _, resource := range names {
		answer.Resources = keep(answer.Resources, resource)
	}
	return answer
}

// keep adds a resource that is safe to name and not named yet.
func keep(resources []Resource, resource Resource) []Resource {
	if len(resources) >= maxResources || !slices.Contains(kinds(), resource.Kind) ||
		!resourceName.MatchString(resource.Name) || slices.Contains(resources, resource) {
		return resources
	}
	return append(resources, resource)
}

// write answers an allowed call with its answer.
func write(w http.ResponseWriter, status int, answer Answer) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(answer)
}

// refuse answers a refusal with its route status and sentence; the sentence names the fix and never a driver error.
func refuse(w http.ResponseWriter, route chain.Route, code string) {
	chain.WriteRefusal(w, route.Refuse(code))
}

// record is the audit line of the request, with how it ended.
func (h *operations) record(c *asked, outcome, code string) error {
	record := OperationRecord{
		At: h.o.Now(), Operation: auditName(c.operation), Location: c.location, Environment: c.environment,
		Signer: c.who.kind, KeyID: c.who.key, Digest: c.digest, Outcome: outcome, Code: code, Person: c.person(),
	}
	if h.o.Server != nil {
		record.Server = h.o.Server()
	}
	return h.o.Audit.Operation(record)
}

// refuse audits a refusal and answers it. A refusal that cannot be audited is still a refusal.
func (h *operations) refuse(w http.ResponseWriter, c *asked, code string) {
	outcome := auditRefused
	if code == chain.CodeLocationDriverFailed || code == chain.CodeLocationRoleRefused {
		outcome = auditFailed
	}
	_ = h.record(c, outcome, code)
	refused := chain.LocationOperationsRoute().Refuse(code)
	if code == chain.CodeLocationShared && len(c.sharing) > 1 {
		refused.Sentence = sharedSentence(c.location, c.sharing)
	}
	explain(&refused, c.failed)
	chain.WriteRefusal(w, refused)
}

// answer audits how the request ended, then answers it.
func (h *operations) answer(w http.ResponseWriter, c *asked, answer contract.GateUploadOperationAnswer, ended string) {
	if h.record(c, ended, "") != nil && !h.goesOn(c) {
		chain.WriteRefusal(w, chain.LocationOperationsRoute().Refuse(chain.CodeStateNotWritable))
		return
	}
	if c.auditGap {
		gap, result := true, contract.GateUploadOperationResult{}
		if answer.Result != nil {
			result = *answer.Result
		}
		result.AuditGap = &gap
		answer.Result = &result
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(answer)
}
