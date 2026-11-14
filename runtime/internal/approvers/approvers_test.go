package approvers

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const file = `{"format":1,"people":{
"maya":{"roles":["finance"],"channels":{"slack":"U02FINANCE1"}},
"sara":{"roles":["support-lead"],"channels":{"slack":"U01SUPPORT1"}}}}`

func written(t *testing.T, text string) File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "approvers.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return File{Path: path}
}

func TestLookupMapsOnlyAnExactUserID(t *testing.T) {
	f := written(t, file)
	cases := []struct {
		name, connection, user, want string
	}{
		{"AC-41: the exact Slack user id maps sara", slackChannel, "U01SUPPORT1", saraName},
		{"AC-41: a display name maps nobody", slackChannel, saraName, ""},
		{"AC-41: an email maps nobody", slackChannel, "sara@acme.example", ""},
		{"AC-4: an unknown user id maps nobody", slackChannel, "U09NOBODY1", ""},
		{"AC-41: the id under another connection maps nobody", "teams", "U01SUPPORT1", ""},
		{"an empty user maps nobody", slackChannel, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			who, found, err := f.Lookup(c.connection, c.user)
			if err != nil {
				t.Fatal(err)
			}
			if who.Name != c.want || found != (c.want != "") {
				t.Errorf("got %q %v, want %q", who.Name, found, c.want)
			}
		})
	}
}

func TestAC23ARemovedEntryStopsMappingAtOnce(t *testing.T) {
	f := written(t, file)
	if _, found, _ := f.Lookup(slackChannel, "U01SUPPORT1"); !found {
		t.Fatal("got unmapped before the removal, want sara")
	}
	if err := os.WriteFile(f.Path, []byte(`{"format":1,"people":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := f.Lookup(slackChannel, "U01SUPPORT1"); found {
		t.Error("got mapped after the removal, want unmapped")
	}
}

func TestAFileThatCannotBeTrustedMapsNobody(t *testing.T) {
	cases := []struct {
		name string
		file File
		err  bool
	}{
		{"no path", File{}, false},
		{"a missing file", File{Path: filepath.Join(t.TempDir(), "none.json")}, false},
		{"not JSON", written(t, "{"), true},
		{"a display name in place of an id", written(t,
			`{"format":1,"people":{"sara":{"roles":[],"channels":{"slack":"Sara"}}}}`), true},
		{"a directory", File{Path: t.TempDir()}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, found, err := c.file.Lookup(slackChannel, "Sara")
			if found || (err != nil) != c.err {
				t.Errorf("got %v %v, want unmapped with error %v", found, err, c.err)
			}
			if c.err && !errors.Is(err, ErrInvalid) {
				t.Errorf("got %v, want ErrInvalid", err)
			}
		})
	}
}

func TestASchemaThatDoesNotCompileMapsNobody(t *testing.T) {
	held := contractSchema
	contractSchema = []byte("{")
	defer func() { contractSchema = held }()
	if _, err := Parse([]byte(file)); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}

func TestSlotJudgesAVerifiedIdentity(t *testing.T) {
	open := store.Approval{Approvers: []string{supportLead, financeRole}, Count: 2}
	answered := open
	answered.Answers = []store.Answer{{Slot: supportLead, By: saraName}}
	other := open
	other.Answers = []store.Answer{{Slot: financeRole, By: "olu"}}
	sara := Identity{Name: saraName, Roles: []string{supportLead}}
	cases := []struct {
		name     string
		approval store.Approval
		who      Identity
		starter  events.Actor
		slot     string
		err      error
	}{
		{"a role names the slot", open, sara, events.Actor{}, supportLead, nil},
		{"the identity names the slot", open, Identity{Name: financeRole}, events.Actor{}, financeRole, nil},
		{
			"AC-5: no slot for the roles", open,
			Identity{Name: "kim", Roles: []string{"warehouse"}},
			events.Actor{},
			"",
			ErrIneligible,
		},
		{"AC-6: the run's own starter", open, sara, events.Actor{Kind: events.ActorKey, Name: saraName}, "", ErrStarter},
		{"AC-7: an identity that answered already", answered, sara, events.Actor{}, "", store.ErrAlreadyAnswered},
		{
			"AC-18: its slot taken by another", other,
			Identity{Name: "maya", Roles: []string{financeRole}},
			events.Actor{},
			"", store.ErrAlreadyAnswered,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			slot, err := Slot(c.approval, c.who, c.starter, "")
			if slot != c.slot || !errors.Is(err, c.err) {
				t.Errorf("got %q %v, want %q %v", slot, err, c.slot, c.err)
			}
		})
	}
}

const (
	financeRole  = "finance"
	saraName     = "sara"
	slackChannel = "slack"
	supportLead  = "support-lead"
)

func TestAC2AConsoleNameFindsItsPersonAndRolesByNameOnly(t *testing.T) {
	f := written(t, file)
	cases := []struct {
		name, given, want string
	}{
		{"the typed name maps sara with her role", saraName, saraName},
		{"a user id maps nobody", "U02FINANCE1", ""},
		{"a name not in the file maps nobody", "local developer", ""},
		{"an empty name maps nobody", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			who, found, err := f.Person(c.given)
			if err != nil || who.Name != c.want || found != (c.want != "") {
				t.Errorf("got %+v %v %v, want %q", who, found, err, c.want)
			}
		})
	}
	if who, _, _ := f.Person(saraName); len(who.Roles) != 1 || who.Roles[0] != supportLead {
		t.Errorf("got %+v, want the support-lead role", who)
	}
	if _, found, err := written(t, "{").Person(saraName); found || !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v %v, want nobody and ErrInvalid", found, err)
	}
}

func TestSlotHonoursAWantedSlotAndKeepsTheOpenSlotOfAnApprovalNamingNone(t *testing.T) {
	both := store.Approval{Approvers: []string{supportLead, financeRole}, Count: 1}
	chief := Identity{Name: "chief", Roles: []string{supportLead, financeRole}}
	if slot, err := Slot(both, chief, events.Actor{}, financeRole); slot != financeRole || err != nil {
		t.Errorf("got %q %v, want the wanted finance slot", slot, err)
	}
	sara := Identity{Name: saraName, Roles: []string{supportLead}}
	if _, err := Slot(both, sara, events.Actor{}, financeRole); !errors.Is(err, ErrIneligible) {
		t.Errorf("got %v, want a wanted slot outside her roles refused", err)
	}
	if slot, err := Slot(both, sara, events.Actor{}, "nobody"); slot != "nobody" || err != nil {
		t.Errorf("got %q %v, want a slot the approval lacks left for the store", slot, err)
	}
	open := store.Approval{Count: 1}
	anyone := Identity{Name: "anyone"}
	if slot, err := Slot(open, anyone, events.Actor{}, ""); slot != "" || err != nil {
		t.Errorf("got %q %v, want the open slot kept", slot, err)
	}
	starter := events.Actor{Kind: events.ActorKey, Name: anyone.Name}
	if _, err := Slot(open, anyone, starter, ""); !errors.Is(err, ErrStarter) {
		t.Errorf("got %v, want the starter refused on an open slot", err)
	}
}
