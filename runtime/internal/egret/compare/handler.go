package compare

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

// Options are what the comparison page needs: everything the viewing link needs (the names page's Options), and the
// releases to read. A nil Releases leaves the page not set up. SettingsOf is settings.CodeSettingsOf when nil.
type Options struct {
	View       viewlink.Options
	Releases   Releases
	SettingsOf SettingsOf
}

// Answer is what a compare link opens: the two columns, the state the comparison ended on and, when they differ, the
// flow rows and the setting rows. Words holds the fixed words the page draws. It holds no person and no reach.
type Answer struct {
	Purpose     string            `json:"purpose"`
	Environment string            `json:"environment"`
	State       string            `json:"state"`
	Columns     []Column          `json:"columns,omitempty"`
	Flows       []Row             `json:"flows"`
	Settings    []Row             `json:"settings"`
	Words       map[string]string `json:"words"`
}

// words are the fixed words the page draws around the rows.
func words() map[string]string {
	return map[string]string{"item": "What", "change": "Change", "flows": "Flows", "settings": "Settings"}
}

// NewHandler serves the comparison page on GET /_baori/v1/compare and its link on POST /_baori/v1/compare, each
// behind the per-caller limiter. The connector mounts it on chain.ComparePagePattern and chain.ComparePattern. It
// opens only a link of purpose compare, bound to the viewer's person and passkey, logs every view, and is framed by
// Egret's origin alone.
func NewHandler(opts Options) http.Handler {
	spec := viewlink.Spec{
		Purpose: viewlink.PurposeCompare, PagePattern: chain.ComparePagePattern, Route: chain.CompareRoute(),
		Title: "Compare with production", Waiting: "Waiting for the link from Egret.", Kind: "compare",
		Script: pages.CompareScript, Style: pages.CompareStylePath, Sentences: viewlink.CompareSentences(),
	}
	if opts.Releases != nil {
		spec.Answer = opts.answer
	}
	return viewlink.NewPurposeHandler(opts.View, spec)
}

// answer compares the link's environment with production, or, for a production link, production now with the release
// before it.
func (o Options) answer(ctx context.Context, link viewlink.Link, _ contract.TrustPolicy) (any, error) {
	read := o.SettingsOf
	if read == nil {
		read = settings.CodeSettingsOf
	}
	out := Answer{
		Purpose: link.Purpose, Environment: link.Environment, State: StateDiffers, Flows: []Row{}, Settings: []Row{},
		Words: words(),
	}
	sides, state, err := o.sides(ctx, link.Environment)
	if err != nil || state != "" {
		out.State = state
		return out, err
	}
	out.Columns = []Column{columnOf(sides[0].title, sides[0].release), columnOf(sides[1].title, sides[1].release)}
	if out.Flows, out.Settings, err = o.rows(read, sides[0].release, sides[1].release); err != nil {
		return nil, err
	}
	if len(out.Flows) == 0 && len(out.Settings) == 0 {
		out.State = StateSame
	}
	return out, nil
}

// side is one column of the comparison: its title and the release it shows.
type side struct {
	title   string
	release Release
}

// sides are the two columns: the reference first, then the one compared with it. It gives a state instead when there
// is nothing to compare: nothing live in production, or no second release.
func (o Options) sides(ctx context.Context, environment string) ([2]side, string, error) {
	live, err := o.Releases.List(ctx, production)
	if err != nil || len(live) == 0 {
		return [2]side{}, StateNoProduction, err
	}
	if environment == production {
		if len(live) < 2 {
			return [2]side{}, StateNoOther, nil
		}
		return [2]side{{"Production before", live[1]}, {"Production now", live[0]}}, "", nil
	}
	others, err := o.Releases.List(ctx, environment)
	if err != nil || len(others) == 0 {
		return [2]side{}, StateNoOther, err
	}
	return [2]side{{"Production", live[0]}, {environment, others[0]}}, "", nil
}

// rows are the flow rows and the setting rows between two releases.
func (o Options) rows(read SettingsOf, base, next Release) (flows, settingRows []Row, err error) {
	was, err := releaseOf(base)
	if err != nil {
		return nil, nil, err
	}
	now, err := releaseOf(next)
	if err != nil {
		return nil, nil, err
	}
	flows = diff(flowFacts(was), flowFacts(now))
	var before, after []fact
	for _, agent := range union(agentsOf(was), agentsOf(now)) {
		before = append(before, settingFacts(read, base.Payload, agent)...)
		after = append(after, settingFacts(read, next.Payload, agent)...)
	}
	return flows, diff(before, after), nil
}

// releaseOf reads a release payload. A payload that does not read is a failed view, naming no detail.
func releaseOf(release Release) (contract.Release, error) {
	var out contract.Release
	if err := json.Unmarshal(release.Payload, &out); err != nil {
		return contract.Release{}, err
	}
	return out, nil
}

// union is the names of both lists, once each.
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, name := range append(append([]string{}, a...), b...) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}
