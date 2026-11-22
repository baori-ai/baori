package picture

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// WireKey is a thing's key as picture.json names it.
type WireKey struct {
	Tool     string `json:"tool"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Personal bool   `json:"personal"`
}

// WireHolder is who holds a thing as picture.json names it.
type WireHolder struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
}

// WireFrom is where a happening came from.
type WireFrom struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// WireTouch is what a happening says about one thing.
type WireTouch struct {
	Kind   string      `json:"kind"`
	Keys   []WireKey   `json:"keys"`
	State  string      `json:"state,omitempty"`
	Holder *WireHolder `json:"holder,omitempty"`
}

// WireHappening is a happening as picture.json names it. Its id may be left out on the way in.
type WireHappening struct {
	ID       string      `json:"id,omitempty"`
	Tool     string      `json:"tool"`
	SourceID string      `json:"sourceId"`
	At       time.Time   `json:"at"`
	From     WireFrom    `json:"from"`
	What     string      `json:"what"`
	Touches  []WireTouch `json:"touches"`
	Handler  string      `json:"handler,omitempty"`
}

// WireThing is a thing as picture.json names it.
type WireThing struct {
	ID        string     `json:"id"`
	Group     string     `json:"group"`
	Kind      string     `json:"kind"`
	Keys      []WireKey  `json:"keys"`
	State     string     `json:"state"`
	Holder    WireHolder `json:"holder"`
	Since     time.Time  `json:"since"`
	Next      string     `json:"next,omitempty"`
	Floor     string     `json:"floor,omitempty"`
	DataClass string     `json:"dataClass"`
	Links     []string   `json:"links"`
}

func keysWire(keys []brain.Key) []WireKey {
	wire := make([]WireKey, len(keys))
	for n, key := range keys {
		wire[n] = WireKey(key)
	}
	return wire
}

func keysBrain(wire []WireKey) []brain.Key {
	var keys []brain.Key
	for _, key := range wire {
		keys = append(keys, brain.Key(key))
	}
	return keys
}

// Happening reads a happening off the wire.
func (w WireHappening) Happening() brain.Happening {
	h := brain.Happening{
		ID: w.ID, Tool: w.Tool, SourceID: w.SourceID, At: w.At, FromKind: w.From.Kind, FromName: w.From.Name,
		What: w.What, Handler: w.Handler,
	}
	for _, touch := range w.Touches {
		t := brain.Touch{Kind: touch.Kind, State: touch.State, Keys: keysBrain(touch.Keys)}
		if touch.Holder != nil {
			t.Holder = &brain.Holder{Kind: touch.Holder.Kind, Name: touch.Holder.Name}
		}
		h.Touches = append(h.Touches, t)
	}
	return h
}

// HappeningWire puts a happening on the wire.
func HappeningWire(h brain.Happening) WireHappening {
	w := WireHappening{
		ID: h.ID, Tool: h.Tool, SourceID: h.SourceID, At: h.At, From: WireFrom{Kind: h.FromKind, Name: h.FromName},
		What: h.What, Handler: h.Handler, Touches: []WireTouch{},
	}
	for _, touch := range h.Touches {
		t := WireTouch{Kind: touch.Kind, State: touch.State, Keys: keysWire(touch.Keys)}
		if touch.Holder != nil {
			t.Holder = &WireHolder{Kind: touch.Holder.Kind, Name: touch.Holder.Name}
		}
		w.Touches = append(w.Touches, t)
	}
	return w
}

// ThingWire puts a thing on the wire; a personal key is a keyed digest already.
func ThingWire(t brain.Thing) WireThing {
	links := t.Links
	if links == nil {
		links = []string{}
	}
	return WireThing{
		ID: t.ID, Group: string(t.Group), Kind: t.Kind, Keys: keysWire(t.Keys), State: t.State,
		Holder: WireHolder{Kind: t.Holder.Kind, Name: t.Holder.Name}, Since: t.Since, Next: t.Next, Floor: t.Floor,
		DataClass: t.DataClass, Links: links,
	}
}
