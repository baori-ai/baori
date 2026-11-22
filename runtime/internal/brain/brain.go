// Package brain is the Brain's first part, See: the picture of every thing the business cares about and where it
// stands, filed from the happenings of the connected tools, read only. This file is the seam every workstream builds
// against: the types, the settings of .baori/brain.json, the Picture interface and its errors.
package brain

import (
	"context"
	"errors"
	"time"
)

// Group is one of the eight kinds of thing a business holds. A thing's kind is its specific type; its group is one of
// these.
type Group string

// The eight groups.
const (
	GroupMarket    Group = "market"
	GroupOffer     Group = "offer"
	GroupCustomers Group = "customers"
	GroupWork      Group = "work"
	GroupMoney     Group = "money"
	GroupPeople    Group = "people"
	GroupNumbers   Group = "numbers"
	GroupRules     Group = "rules"
)

// Groups lists the eight groups in order.
func Groups() []Group {
	return []Group{
		GroupMarket, GroupOffer, GroupCustomers, GroupWork, GroupMoney, GroupPeople, GroupNumbers, GroupRules,
	}
}

// The kinds of holder. A person holder's name is a role reference, never a person's name.
const (
	HolderAgent  = "agent"
	HolderPerson = "person"
	HolderNobody = "nobody"
)

// The data classes of a thing.
const (
	ClassPublic   = "public"
	ClassInternal = "internal"
	ClassPersonal = "personal"
	ClassSecret   = "secret"
)

// The kinds of who a happening came from.
const (
	FromTool   = "tool"
	FromAgent  = "agent"
	FromPerson = "person"
)

// DefaultStuckDays is how long a held thing waits before it is stuck, when its kind says nothing.
const DefaultStuckDays = 7

// IntakeTake is the most happenings one intake tick files, IntakePage at a time.
const (
	IntakeTake = 5000
	IntakePage = 500
)

// Key is one of a thing's ids in one connected tool. A personal key's value is kept only as a keyed digest.
type Key struct {
	Tool     string
	Name     string
	Value    string
	Personal bool
}

// Holder is who holds a thing now: an agent, a person by role, or nobody.
type Holder struct {
	Kind string
	Name string
}

// Thing is one small record of the picture.
type Thing struct {
	ID        string
	Group     Group
	Kind      string
	Keys      []Key
	State     string
	Holder    Holder
	Since     time.Time
	Next      string
	Floor     string
	DataClass string
	Links     []string
	Updated   time.Time
}

// Touch is what a happening says about one thing: its kind, its keys, and its state and holder when they changed.
type Touch struct {
	Kind   string
	Keys   []Key
	State  string
	Holder *Holder
}

// Happening is one thing that happened in a connected tool, by an agent or by a person, with the things it touched
// and the agent that handles it, empty when none does.
type Happening struct {
	ID       string
	Tool     string
	SourceID string
	At       time.Time
	FromKind string
	FromName string
	What     string
	Touches  []Touch
	Handler  string
}

// Filed is what filing a happening did.
type Filed struct {
	Happening string
	Things    []string
	Created   int
	Linked    int
	Duplicate bool
	JoinFlags []string
}

// Stuck is a held thing waiting past its kind's stuck age.
type Stuck struct {
	Thing Thing
	Days  int
}

// Unhandled is happenings no agent handles, counted by kind and what.
type Unhandled struct {
	Kind  string
	What  string
	Count int
}

// Measures is the picture in counts.
type Measures struct {
	ByGroup     map[Group]int
	ByKindState map[string]map[string]int
	Stuck       int
	Unhandled   int
	Queued      int
	JoinFlags   int
}

// Query narrows a list of things; Limit zero is IntakePage.
type Query struct {
	Group  Group
	Kind   string
	State  string
	Cursor string
	Limit  int
}

// KindSettings is one kind of thing: its group, its states, the keys that match it, its personal keys and its stuck
// age in days.
type KindSettings struct {
	Group     Group    `json:"group"`
	States    []string `json:"states"`
	Match     []string `json:"match,omitempty"`
	Personal  []string `json:"personal,omitempty"`
	StuckDays int      `json:"stuckDays"`
}

// Input is a connection whose events are filed as happenings, and the tool they are filed under.
type Input struct {
	Connection string   `json:"connection"`
	Events     []string `json:"events"`
	Tool       string   `json:"tool"`
}

// SettingsFormat is the format of .baori/brain.json.
const SettingsFormat = 1

// Settings is .baori/brain.json, as brain.json gives it.
type Settings struct {
	Format int                     `json:"format"`
	Kinds  map[string]KindSettings `json:"kinds"`
	Inputs []Input                 `json:"inputs"`
	Floors []string                `json:"floors"`
}

// StuckAfter gives how long a held thing of a kind waits before it is stuck.
func (s Settings) StuckAfter(kind string) time.Duration {
	days := s.Kinds[kind].StuckDays
	if days < 1 {
		days = DefaultStuckDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// Picture is the picture of one environment, every call by tenant.
type Picture interface {
	// Queue keeps happenings waiting to be filed, once per tool and source id, and says how many were new.
	Queue(ctx context.Context, tenant string, hs []Happening) (int, error)
	// Take gives one page of the waiting happenings that are not parked, oldest first, and the next cursor.
	Take(ctx context.Context, tenant, cursor string, limit int) ([]Happening, string, error)
	// File files a happening once per tool and source id, finding each thing by any of its keys.
	File(ctx context.Context, tenant string, h Happening) (Filed, error)
	// Park keeps a happening that failed to file waiting with its error, out of Take.
	Park(ctx context.Context, tenant string, h Happening, cause error) error
	Thing(ctx context.Context, tenant, id string) (Thing, bool, error)
	Things(ctx context.Context, tenant string, q Query) ([]Thing, string, error)
	// Stuck gives every held thing waiting at least its kind's stuck age at now.
	Stuck(ctx context.Context, tenant string, now time.Time) ([]Stuck, error)
	Unhandled(ctx context.Context, tenant string) ([]Unhandled, error)
	Measures(ctx context.Context, tenant string, now time.Time) (Measures, error)
	// Sweep forgets the happenings before a time and their touches, keeping the things, and says how many it forgot.
	Sweep(ctx context.Context, tenant string, before time.Time) (int, error)
}

// The errors of the picture.
var (
	ErrUnknownKind  = errors.New("the kind of thing is not in brain.json")
	ErrUnknownState = errors.New("the state is not one of its kind's states")
	ErrBadHolder    = errors.New("a holder is an agent, a person by role, or nobody")
)
