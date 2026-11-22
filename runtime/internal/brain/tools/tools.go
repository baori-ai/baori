// Package tools registers the Brain's built-in tools on the baori connection: picture.take and picture.file for intake
// alone, and picture.read, picture.stuck, picture.unhandled and picture.measures, read only, for intake, watch and
// brief. No tool reads or writes a connected document, and none is offered to a customer agent. Every call is scoped
// to the calling run's tenant, and no answer carries more than the picture holds.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/events"
)

// The keys of the answers the tools share.
const (
	keyNext   = "next"
	keyThings = "things"
)

// The three Brain agents a tool is offered to.
const (
	Intake = "intake"
	Watch  = "watch"
	Brief  = "brief"
)

// Scanner is the stuck rule: it flags what is newly stuck and gives it.
type Scanner interface {
	Scan(ctx context.Context, tenant string) ([]brain.Stuck, error)
}

// Deps is what the tools run over: the picture, the stuck rule and the clock.
type Deps struct {
	Picture brain.Picture
	Stuck   Scanner
	Now     func() time.Time
	// Emit gives an event to the run's event stream; its value holds ids, codes, counts and timestamps only.
	Emit func(ctx context.Context, tenant, name string, value map[string]any)
}

func unmarshal(input json.RawMessage, into any) error {
	if len(input) == 0 {
		return nil
	}
	if err := json.Unmarshal(input, into); err != nil {
		return fmt.Errorf("the input of the tool is not what it takes: %w", err)
	}
	return nil
}

func tool(name, access, description string, agents []string, input, output string, run builtin.Func) builtin.Tool {
	return builtin.Tool{
		Name: name, Access: access, Description: description, Agents: agents, Input: json.RawMessage(input),
		Output: json.RawMessage(output), Run: run,
	}
}

// Register adds the Brain's tools to the registry.
func Register(r *builtin.Registry, d Deps) error {
	every := []string{Intake, Watch, Brief}
	for _, t := range []builtin.Tool{
		tool("picture.take", builtin.AccessRead, "Takes one page of queued happenings, oldest first.", []string{Intake},
			takeIn, takeOut, d.take),
		tool("picture.file", builtin.AccessWrite, "Files one happening in the picture, once per tool and source id.",
			[]string{Intake}, fileIn, fileOut, d.file),
		tool("picture.read", builtin.AccessRead, "Reads one thing by id, or one page of things by group, kind and state.",
			every, readIn, readOut, d.read),
		tool("picture.stuck", builtin.AccessRead, "Lists the things stuck past their kind's stuck age and flags new ones.",
			every, `{"type":"object"}`, stuckOut, d.stuck),
		tool("picture.unhandled", builtin.AccessRead, "Counts the happenings no agent handles, by kind and what.", every,
			`{"type":"object"}`, unhandledOut, d.unhandled),
		tool("picture.measures", builtin.AccessRead, "Counts the picture by group, kind and state, with the problems.",
			every, `{"type":"object"}`, measuresOut, d.measures),
	} {
		if err := r.Register(t); err != nil {
			return err
		}
	}
	return nil
}

const (
	takeIn  = `{"type":"object","properties":{"cursor":{"type":"string"},"limit":{"type":"integer","maximum":500}}}`
	takeOut = `{"type":"object","required":["happenings","next"],"properties":{"happenings":{"type":"array"},` +
		`"next":{"type":"string"}}}`
	fileIn = `{"type":"object","required":["tool","sourceId","at","from","what","touches"],"properties":{` +
		`"tool":{"type":"string"},"sourceId":{"type":"string"},"what":{"type":"string"},"touches":{"type":"array"}}}`
	fileOut = `{"type":"object","required":["happening","things","created","linked","duplicate"]}`
	readIn  = `{"type":"object","properties":{"id":{"type":"string"},"group":{"type":"string"},` +
		`"kind":{"type":"string"},"state":{"type":"string"},"cursor":{"type":"string"},"limit":{"type":"integer"}}}`
	readOut      = `{"type":"object","required":["things","next"]}`
	stuckOut     = `{"type":"object","required":["stuck"]}`
	unhandledOut = `{"type":"object","required":["unhandled","total"]}`
	measuresOut  = `{"type":"object","required":["byGroup","byKindState","stuck","unhandled","queued","joinFlags"]}`
)

func (d Deps) take(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in struct {
		Cursor string `json:"cursor"`
		Limit  int    `json:"limit"`
	}
	if err := unmarshal(input, &in); err != nil {
		return nil, err
	}
	page, next, err := d.Picture.Take(ctx, c.Tenant, in.Cursor, min(in.Limit, brain.IntakePage))
	wire := make([]picture.WireHappening, len(page))
	for n, h := range page {
		wire[n] = picture.HappeningWire(h)
	}
	return map[string]any{"happenings": wire, keyNext: next}, err
}

func (d Deps) file(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in picture.WireHappening
	if err := unmarshal(input, &in); err != nil {
		return nil, err
	}
	filed, err := d.Picture.File(ctx, c.Tenant, in.Happening())
	if err != nil {
		return nil, err
	}
	if !filed.Duplicate && d.Emit != nil {
		d.Emit(ctx, c.Tenant, events.NamePictureFiled, map[string]any{
			"happening": filed.Happening, keyThings: len(filed.Things), "created": filed.Created, "linked": filed.Linked,
		})
	}
	return map[string]any{
		"happening": filed.Happening, keyThings: nonNil(filed.Things), "created": filed.Created, "linked": filed.Linked,
		"duplicate": filed.Duplicate, "joinFlags": nonNil(filed.JoinFlags),
	}, nil
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}
