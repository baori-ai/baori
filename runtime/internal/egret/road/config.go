package road

import (
	"context"
	"net/http"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// streamConfig is the sequence stream of config versions; each agent has its own, config/<agent>, per environment,
// apart from the desired-state stream (INV-3).
const streamConfig = "config/"

// The production environment, which the trust policy never lists and which takes strict presence keys alone.
const production = "production"

// CodeSettings gives the code version settings of an agent serving in an environment, read from the signed release
// it runs (settings.CodeSettingsOf over the verified release payload). Found false is an agent with no release there.
type CodeSettings func(ctx context.Context, agent, environment string) (contract.CodeSettings, bool, error)

// ConfigOptions is what the config route needs: the policy store whose digest each reply names, the policy signers,
// the code version settings of each agent, the owner mark, the road's sequences, the applied versions, the clock and
// the per-caller limiter (nil is the route default).
type ConfigOptions struct {
	Policies  chain.PolicyStore
	Signers   seams.PolicySigners
	Code      CodeSettings
	Owners    settings.Owners
	Sequences *Sequences
	// Applied keeps the applied version per agent and environment; settings.NewOverlay over the same store (or the
	// same folder) lays it over each new run. Nil keeps one in memory.
	Applied *settings.Store
	// OnApply is told each version that applied, after it is stored, such as to report it in observed state. Nil
	// tells nobody.
	OnApply func(settings.Applied)
	Now     seams.Now
	Limiter *chain.Limiter
}

// configHandler is PUT /_baori/v1/environments/{environment}/config.
type configHandler struct {
	base
	o     ConfigOptions
	locks *settings.Locks
}

// NewConfigHandler is the config route (FR-4, OQ-1), behind its limiter and 256 KiB body limit. Mount it on
// chain.ConfigPattern, wrapped with WithOnRefuse so each refusal code reaches observed state.
func NewConfigHandler(o ConfigOptions) http.Handler {
	if o.Sequences == nil {
		o.Sequences = &Sequences{}
	}
	if o.Applied == nil {
		o.Applied = &settings.Store{}
	}
	h := configHandler{base: base{policies: o.Policies, now: o.Now}, o: o, locks: &settings.Locks{}}
	return mounted(chain.ConfigRoute(), o.Limiter, o.Now, h)
}

// configRefusal is a refusal code and, for config-invalid and config-unfit, the rule behind it.
type configRefusal struct {
	code   string
	detail string
}

// verifiedConfig is a config version that passed every check before the chain: the document, its exact signed bytes,
// their digest, who signed it and the code version it fits.
type verifiedConfig struct {
	version contract.ConfigVersion
	payload []byte
	digest  string
	signed  seams.SignedBy
	code    contract.CodeSettings
}

// ServeHTTP checks, in this order and before anything applies: the path environment, the media type, the bundle and
// its payload type (bad-bundle), a signature under the current policy (signer-not-trusted), the config-version writer
// rules again on the verified payload, people and secrets included (config-invalid), that it names the path
// environment (config-other-environment), an environment the policy holds (config-unknown-environment), a signing key
// allowed there, a presence key on production (signer-not-trusted), and the fit with the code version
// (config-unfit). Then, under the agent's and environment's one lock: the chain (already-applied,
// config-sequence-stale, config-chain-broken), the owner rule for a widening or unknown change (config-not-owner),
// and the apply for new runs.
func (h configHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.ConfigRoute()
	environment, ok := route.Environment(r)
	if !ok {
		h.refuseConfig(w, route, configRefusal{code: chain.CodeConfigUnknownEnvironment})
		return
	}
	if !mediaIs(r.Header.Get("Content-Type"), bundleType) {
		h.refuseConfig(w, route, configRefusal{code: chain.CodeWrongMediaType})
		return
	}
	verified, refusal := h.verified(r, environment)
	if refusal.code != "" {
		h.refuseConfig(w, route, refusal)
		return
	}
	state, refusal := h.apply(verified)
	if refusal.code != "" {
		h.refuseConfig(w, route, refusal)
		return
	}
	h.answer(w, http.StatusOK, map[string]any{
		"state": state, "agent": string(verified.version.Agent), keyEnvironment: environment,
		"sequence": verified.version.Sequence, "digest": verified.digest,
	})
}

// verified reads, verifies and checks the body up to the fit, or gives the refusal.
func (h configHandler) verified(r *http.Request, environment string) (verifiedConfig, configRefusal) {
	bundle, code := readBody(r)
	if code != "" {
		return verifiedConfig{}, configRefusal{code: code}
	}
	payload, ok := signedPayload(bundle, dsse.PayloadTypeConfigVersion)
	if !ok {
		return verifiedConfig{}, configRefusal{code: chain.CodeBadBundle}
	}
	if h.o.Signers == nil {
		return verifiedConfig{}, configRefusal{code: chain.CodeSignerNotTrusted}
	}
	signed, err := h.o.Signers(r.Context(), bundle, dsse.PayloadTypeConfigVersion)
	if err != nil {
		return verifiedConfig{}, configRefusal{code: signerCode(err, chain.CodeSignerNotTrusted)}
	}
	version, problems := settings.CheckConfigVersion(payload)
	if len(problems) > 0 {
		return verifiedConfig{}, configRefusal{code: chain.CodeConfigInvalid, detail: problems[0].Code}
	}
	if code := allowedIn(signed, environment, version.Environment); code != "" {
		return verifiedConfig{}, configRefusal{code: code}
	}
	codeSettings, refusal := h.fits(r.Context(), version)
	if refusal.code != "" {
		return verifiedConfig{}, refusal
	}
	return verifiedConfig{
		version: version, payload: payload, digest: settings.DigestOf(payload), signed: signed, code: codeSettings,
	}, configRefusal{}
}

// allowedIn refuses a version for another environment than the path's, an environment the policy does not hold, and
// a version no key allowed in the environment signed: strict keys anywhere, test keys on a test environment, and only
// presence keys on production.
func allowedIn(signed seams.SignedBy, environment, named string) string {
	if named != environment {
		return chain.CodeConfigOtherEnvironment
	}
	scopes := chain.ScopesFor(signed.Policy, environment)
	if len(scopes) == 0 {
		return chain.CodeConfigUnknownEnvironment
	}
	for _, key := range signed.Policy.Keys {
		if !slices.Contains(signed.KeyIDs, string(key.KeyID)) || (environment == production && !key.Presence) {
			continue
		}
		if slices.ContainsFunc(key.Scope, func(scope string) bool { return slices.Contains(scopes, scope) }) {
			return ""
		}
	}
	return chain.CodeSignerNotTrusted
}

// fits gives the code version the version is fitted to, or config-unfit with the first fit rule that refused it.
func (h configHandler) fits(ctx context.Context, version contract.ConfigVersion,
) (contract.CodeSettings, configRefusal) {
	if h.o.Code == nil {
		return contract.CodeSettings{}, configRefusal{code: chain.CodeConfigUnfit, detail: settings.CodeNotDeclaredByCode}
	}
	code, found, err := h.o.Code(ctx, string(version.Agent), version.Environment)
	switch {
	case err != nil:
		return contract.CodeSettings{}, configRefusal{code: chain.CodeStateNotWritable}
	case !found:
		return contract.CodeSettings{}, configRefusal{code: chain.CodeConfigUnfit, detail: settings.CodeAgentNotInRelease}
	}
	if fit := settings.FitOf(code, version); !fit.OK() {
		return contract.CodeSettings{}, configRefusal{code: chain.CodeConfigUnfit, detail: fit.Refusals[0].Code}
	}
	return code, configRefusal{}
}

// apply checks the chain and the owner rule and applies the version, all under one lock per agent and environment,
// so two deliveries at once apply once and a stale or broken version never slips between a check and the apply.
func (h configHandler) apply(v verifiedConfig) (string, configRefusal) {
	agent, environment := string(v.version.Agent), v.version.Environment
	defer h.locks.Lock(agent, environment)()
	applied, found, err := h.o.Applied.Get(agent, environment)
	if err != nil {
		return "", configRefusal{code: chain.CodeStateNotWritable}
	}
	previous := ""
	if v.version.Previous != nil {
		previous = string(*v.version.Previous)
	}
	switch settings.Next(applied, found, v.version.Sequence, previous, v.digest) {
	case settings.AlreadyApplied:
		return settings.AlreadyApplied, configRefusal{}
	case settings.Stale:
		return "", configRefusal{code: chain.CodeConfigSequenceStale}
	case settings.Broken:
		return "", configRefusal{code: chain.CodeConfigChainBroken}
	}
	if refusal := h.owned(v, applied, found); refusal.code != "" {
		return "", refusal
	}
	next := settings.Applied{
		Agent: agent, Environment: environment, Sequence: v.version.Sequence, Digest: v.digest, Payload: v.payload,
	}
	if refusal := h.store(next, applied, found); refusal.code != "" {
		return "", refusal
	}
	if h.o.OnApply != nil {
		h.o.OnApply(next)
	}
	return "applied", configRefusal{}
}

// owned classes the change from the applied version (or the code's starting values when none is applied) and refuses
// a widening or unknown change no owner signed. The owner is read only from Owners and the policy's keys.
func (h configHandler) owned(v verifiedConfig, applied settings.Applied, found bool) configRefusal {
	var previous []contract.SettingValue
	if found {
		before, err := applied.Version()
		if err != nil {
			return configRefusal{code: chain.CodeStateNotWritable}
		}
		previous = before.Values
	}
	change := settings.ClassifyConfigChange(previous, v.version.Values, v.code.Settings)
	if change.Refusal != nil {
		return configRefusal{code: chain.CodeConfigUnfit, detail: change.Refusal.Code}
	}
	if !change.NeedsOwner {
		return configRefusal{}
	}
	owner, err := settings.SignedByOwner(v.signed.Policy, v.signed.KeyIDs, h.o.Owners)
	switch {
	case err != nil:
		return configRefusal{code: chain.CodeStateNotWritable}
	case !owner:
		return configRefusal{code: chain.CodeConfigNotOwner}
	}
	return configRefusal{}
}

// store records the applied version, then takes its sequence on the road's config stream; when the sequence is not
// taken the version before is put back, so the two files never disagree.
func (h configHandler) store(next, before settings.Applied, had bool) configRefusal {
	if err := h.o.Applied.Put(next); err != nil {
		return configRefusal{code: chain.CodeStateNotWritable}
	}
	taken, err := h.o.Sequences.Take(streamConfig+next.Agent, next.Environment, next.Sequence)
	if err == nil && taken {
		return configRefusal{}
	}
	if had {
		_ = h.o.Applied.Put(before)
	} else {
		_ = h.o.Applied.Remove(next.Agent, next.Environment)
	}
	if err != nil {
		return configRefusal{code: chain.CodeStateNotWritable}
	}
	return configRefusal{code: chain.CodeConfigSequenceStale}
}

// refuseConfig answers a refusal with the policy header, its sentence and, when there is one, the rule behind it,
// and hands the code to the OnRefuse hook.
func (h configHandler) refuseConfig(w http.ResponseWriter, route chain.Route, refusal configRefusal) {
	if refusal.detail == "" {
		h.refuse(w, route, refusal.code)
		return
	}
	reportRefusal(w, refusal.code)
	refused := route.Refuse(refusal.code)
	h.answer(w, refused.Status, map[string]string{
		keyCode: refused.Code, keySentence: chain.Sentence(refused.Code), "detail_code": refusal.detail,
	})
}
