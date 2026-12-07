package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// The refusal codes fitOf adds to the declaration codes, as packages/contract/src/settings/fit.ts names them.
const (
	CodeOtherAgent         = "other-agent"
	CodeNotDeclaredYet     = "not-declared-yet"
	CodeNotDeclaredByCode  = "not-declared-by-code"
	CodeHostNotCandidate   = "host-not-candidate"
	CodeUnknownStep        = "unknown-step"
	CodeNotARelease        = "not-a-release"
	CodeAgentNotInRelease  = "agent-not-in-release"
	codeSettingsDocType    = "baori.code-settings"
	codeSettingsSchemaVers = "1.0.0"
)

// FitRefusal is why a config version does not fit: a stable code, one sentence naming the setting and the fix, and
// the key and target it is about.
type FitRefusal struct {
	Code     string
	Sentence string
	Key      string
	Target   *string
}

// Fit is every value in full (the config version's values over the code version's starting values) when the version
// fits, or every refusal when it does not.
type Fit struct {
	Values   []contract.SettingValue
	Refusals []FitRefusal
}

// OK says whether the config version fits.
func (f Fit) OK() bool { return len(f.Refusals) == 0 }

// code is what fitOf reads from a code version: its starting values, candidate hosts and steps.
type code struct {
	starts indexed
	hosts  []string
	steps  []string
}

func codeOf(settings contract.CodeSettings) code {
	known := code{starts: indexed{values: map[string]contract.SettingValue{}}}
	for _, one := range settings.Settings {
		id := idOf(one)
		if _, seen := known.starts.values[id]; !seen {
			known.starts.order = append(known.starts.order, id)
		}
		known.starts.values[id] = one
		if declaration, ok := DeclarationOf(string(one.Key)); ok && declaration.Target == targetStep && one.Target != nil {
			known.steps = append(known.steps, *one.Target)
		}
	}
	for _, host := range settings.Candidates.Hosts {
		known.hosts = append(known.hosts, string(host))
	}
	return known
}

// placeProblem refuses a host that is not a candidate of the code version, or a step it does not have.
func placeProblem(declaration Declaration, value contract.SettingValue, known code) *Refusal {
	where := targetName(value.Target)
	switch {
	case declaration.Target == targetHost && !slices.Contains(known.hosts, where):
		return &Refusal{CodeHostNotCandidate, declaration.Name + " " + where + " is not a candidate host of this code " +
			"version; switch only a declared candidate host, written exactly, or ship a code version that declares it."}
	case declaration.Target == targetStep && !slices.Contains(known.steps, where):
		return &Refusal{CodeUnknownStep, declaration.Name + " is set for step " + where + ", which this code version " +
			"does not have; name a step of the code version."}
	}
	return nil
}

// valueRefusal is why one value does not fit the code version, or nil.
func valueRefusal(value contract.SettingValue, known code) *Refusal {
	declaration, ok := DeclarationOf(string(value.Key))
	if !ok {
		return undeclared(string(value.Key))
	}
	name := declaration.Name
	if declaration.Status == statusWaiting {
		return &Refusal{CodeNotDeclaredYet, name + " is not yet declared by any code version; it arrives when a code " +
			"version declares it, so remove it from this config version."}
	}
	if problem := valueProblem(declaration, value); problem != nil {
		return problem
	}
	if problem := placeProblem(declaration, value, known); problem != nil {
		return problem
	}
	start := known.starts.lookup(idOf(value))
	if start == nil {
		if framework, started := frameworkStart(declaration, value.Target); started {
			start = &framework
		}
	}
	if start == nil {
		return &Refusal{CodeNotDeclaredByCode, name + " is not declared by this code version; remove it, or ship a " +
			"code version that declares it."}
	}
	return ClassifyChange(&declaration, start, &value).Refusal
}

// FitOf says whether a config version fits a code version: each value declared by the table and by this code version,
// of the declared type, inside its bounds, for a step or exact candidate host the code version has, and money in the
// code version's currency. made_for is not checked, so a config version made for another code version, or a rollback
// to older values, runs the same check. Pure: no I/O and no clock.
func FitOf(settings contract.CodeSettings, config contract.ConfigVersion) Fit {
	var refusals []FitRefusal
	if config.Agent != settings.Agent {
		refusals = append(refusals, FitRefusal{
			Code: CodeOtherAgent, Sentence: "This config version is for agent " + string(config.Agent) + ", not " +
				string(settings.Agent) + "; make the config version for " + string(settings.Agent) + ".",
		})
	}
	known := codeOf(settings)
	seen := map[string]bool{}
	for _, value := range config.Values {
		id := idOf(value)
		refusal := valueRefusal(value, known)
		if seen[id] {
			refusal = &Refusal{CodeDuplicate, string(value.Key) + " is set twice for one target; set it once."}
		}
		seen[id] = true
		if refusal != nil {
			refusals = append(refusals, FitRefusal{
				Code: refusal.Code, Sentence: refusal.Sentence, Key: string(value.Key), Target: value.Target,
			})
		}
	}
	if len(refusals) > 0 {
		return Fit{Refusals: refusals}
	}
	values := known.starts
	for _, value := range config.Values {
		id := idOf(value)
		if _, held := values.values[id]; !held {
			values.order = append(values.order, id)
		}
		values.values[id] = value
	}
	out := make([]contract.SettingValue, 0, len(values.order))
	for _, id := range values.order {
		out = append(out, values.values[id])
	}
	return Fit{Values: out}
}

// stepApproval is what the approvals of one step give: its roles, the most approvers any entry needs, its channel.
type stepApproval struct {
	roles   []string
	count   int64
	channel string
}

// one is a setting value of the table's type for a key.
func one(key string, value any, target *string) contract.SettingValue {
	declaration, _ := DeclarationOf(key)
	raw, _ := json.Marshal(value)
	return contract.SettingValue{
		Key: contract.SettingKey(key), Type: contract.SettingType(declaration.Type), Value: raw, Target: target,
	}
}

func approvalValues(approvals []contract.ReleaseAgentDefApprovalsItem) []contract.SettingValue {
	var order []string
	steps := map[string]*stepApproval{}
	for _, approval := range approvals {
		count := int64(1)
		if approval.RequiredCount != nil {
			count = *approval.RequiredCount
		}
		step := string(approval.Step)
		seen, ok := steps[step]
		if !ok {
			seen = &stepApproval{count: count, channel: approval.Channel}
			steps[step] = seen
			order = append(order, step)
		}
		if !slices.Contains(seen.roles, approval.Who) {
			seen.roles = append(seen.roles, approval.Who)
		}
		seen.count = max(seen.count, count)
	}
	var out []contract.SettingValue
	for _, step := range order {
		target, held := step, steps[step]
		out = append(out, one(KeyApprovalCount, held.count, &target), one(KeyApprovalRoles, held.roles, &target),
			one(KeyApprovalChan, held.channel, &target))
	}
	return out
}

// CodeSettingsOf is the code version settings of one agent, read from the payload bytes of a release whose signature
// the caller verified, as codeSettingsOf of @baori/contract reads them: hosts are the declared candidates switched on,
// budgets keep the release's currency, approvals give count, roles and channel per step, and pause and runs per day
// take the framework's starting value. The code version is the SHA-256 of the payload bytes.
func CodeSettingsOf(payload []byte, agent string) (contract.CodeSettings, *Refusal) {
	var release contract.Release
	if json.Unmarshal(payload, &release) != nil || release.DocType == "" {
		return contract.CodeSettings{}, &Refusal{CodeNotARelease, "The signed payload is not a release; verify a " +
			"release envelope, signed with the release payload type."}
	}
	index := slices.IndexFunc(release.Projection.Agents, func(a contract.ReleaseAgentDef) bool {
		return string(a.Name) == agent
	})
	if index < 0 {
		return contract.CodeSettings{}, &Refusal{CodeAgentNotInRelease, "The release has no agent " + agent +
			"; name an agent of the release projection."}
	}
	found := release.Projection.Agents[index]
	var values []contract.SettingValue
	hosts := make([]contract.Host, 0, len(found.Hosts))
	for _, host := range found.Hosts {
		target := host
		values = append(values, one(KeyHostOn, true, &target))
		hosts = append(hosts, contract.Host(host))
	}
	values = append(values, one(KeyBudgetRun, found.Budget.PerRun, nil))
	if found.Budget.PerMonth != nil {
		values = append(values, one(KeyBudgetMonth, *found.Budget.PerMonth, nil))
	}
	values = append(values, approvalValues(found.Approvals)...)
	for _, row := range Table() {
		if start, ok := frameworkStart(row, nil); ok && row.Status == statusReady {
			values = append(values, start)
		}
	}
	sum := sha256.Sum256(payload)
	return contract.CodeSettings{
		Agent: contract.Name(agent), Candidates: contract.CodeSettingsCandidates{Hosts: hosts},
		CodeVersion: contract.Digest("sha256:" + hex.EncodeToString(sum[:])), DocType: codeSettingsDocType,
		SchemaVersion: codeSettingsSchemaVers, Settings: values,
	}, nil
}
