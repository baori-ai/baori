package tools

import (
	"context"
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/builtin"
)

func (d Deps) read(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in struct {
		ID     string `json:"id"`
		Group  string `json:"group"`
		Kind   string `json:"kind"`
		State  string `json:"state"`
		Cursor string `json:"cursor"`
		Limit  int    `json:"limit"`
	}
	if err := unmarshal(input, &in); err != nil {
		return nil, err
	}
	if in.ID != "" {
		thing, found, err := d.Picture.Thing(ctx, c.Tenant, in.ID)
		things := []picture.WireThing{}
		if found {
			things = append(things, picture.ThingWire(thing))
		}
		return map[string]any{keyThings: things, keyNext: ""}, err
	}
	page, next, err := d.Picture.Things(ctx, c.Tenant, brain.Query{
		Group: brain.Group(in.Group), Kind: in.Kind, State: in.State, Cursor: in.Cursor,
		Limit: min(in.Limit, brain.IntakePage),
	})
	things := make([]picture.WireThing, len(page))
	for n, thing := range page {
		things[n] = picture.ThingWire(thing)
	}
	return map[string]any{keyThings: things, keyNext: next}, err
}

func (d Deps) stuck(ctx context.Context, c builtin.Caller, _ json.RawMessage) (any, error) {
	fresh := map[string]bool{}
	if d.Stuck != nil {
		flagged, err := d.Stuck.Scan(ctx, c.Tenant)
		if err != nil {
			return nil, err
		}
		for _, item := range flagged {
			fresh[item.Thing.ID] = true
		}
	}
	all, err := d.Picture.Stuck(ctx, c.Tenant, d.Now())
	items := make([]map[string]any, len(all))
	for n, item := range all {
		items[n] = map[string]any{
			"thing": item.Thing.ID, "group": string(item.Thing.Group), "kind": item.Thing.Kind, "days": item.Days,
			"new": fresh[item.Thing.ID],
		}
	}
	return map[string]any{"stuck": items}, err
}

func (d Deps) unhandled(ctx context.Context, c builtin.Caller, _ json.RawMessage) (any, error) {
	counted, err := d.Picture.Unhandled(ctx, c.Tenant)
	items, total := make([]map[string]any, len(counted)), 0
	for n, each := range counted {
		items[n], total = map[string]any{"kind": each.Kind, "what": each.What, "count": each.Count}, total+each.Count
	}
	return map[string]any{"unhandled": items, "total": total}, err
}

func (d Deps) measures(ctx context.Context, c builtin.Caller, _ json.RawMessage) (any, error) {
	m, err := d.Picture.Measures(ctx, c.Tenant, d.Now())
	if m.ByGroup == nil {
		m.ByGroup = map[brain.Group]int{}
	}
	if m.ByKindState == nil {
		m.ByKindState = map[string]map[string]int{}
	}
	return map[string]any{
		"byGroup": m.ByGroup, "byKindState": m.ByKindState, "stuck": m.Stuck, "unhandled": m.Unhandled,
		"queued": m.Queued, "joinFlags": m.JoinFlags,
	}, err
}
