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
		{"AC-41: the exact Slack user id maps sara", "slack", "U01SUPPORT1", "sara"},
		{"AC-41: a display name maps nobody", "slack", "sara", ""},
		{"AC-41: an email maps nobody", "slack", "sara@acme.example", ""},
		{"AC-4: an unknown user id maps nobody", "slack", "U09NOBODY1", ""},
		{"AC-41: the id under another connection maps nobody", "teams", "U01SUPPORT1", ""},
		{"an empty user maps nobody", "slack", "", ""},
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
	if _, found, _ := f.Lookup("slack", "U01SUPPORT1"); !found {
		t.Fatal("got unmapped before the removal, want sara")
	}
	if err := os.WriteFile(f.Path, []byte(`{"format":1,"people":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := f.Lookup("slack", "U01SUPPORT1"); found {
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
		{"a display name in place of an id", written(t, `{"format":1,"people":{"sara":{"roles":[],"channels":{"slack":"Sara"}}}}`), true},
		{"a directory", File{Path: t.TempDir()}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, found, err := c.file.Lookup("slack", "Sara")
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
	open := store.Approval{Approvers: []string{"support-lead", "finance"}, Count: 2}
	answered := open
	answered.Answers = []store.Answer{{Slot: "support-lead", By: "sara"}}
	other := open
	other.Answers = []store.Answer{{Slot: "finance", By: "olu"}}
	sara := Identity{Name: "sara", Roles: []string{"support-lead"}}
	cases := []struct {
		name     string
		approval store.Approval
		who      Identity
		starter  events.Actor
		slot     string
		err      error
	}{
		{"a role names the slot", open, sara, events.Actor{}, "support-lead", nil},
		{"the identity names the slot", open, Identity{Name: "finance"}, events.Actor{}, "finance", nil},
		{"AC-5: no slot for the roles", open, Identity{Name: "kim", Roles: []string{"warehouse"}}, events.Actor{}, "", ErrIneligible},
		{"AC-6: the run's own starter", open, sara, events.Actor{Kind: events.ActorKey, Name: "sara"}, "", ErrStarter},
		{"AC-7: an identity that answered already", answered, sara, events.Actor{}, "", store.ErrAlreadyAnswered},
		{"AC-18: its slot taken by another", other, Identity{Name: "maya", Roles: []string{"finance"}}, events.Actor{}, "", store.ErrAlreadyAnswered},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			slot, err := Slot(c.approval, c.who, c.starter)
			if slot != c.slot || !errors.Is(err, c.err) {
				t.Errorf("got %q %v, want %q %v", slot, err, c.slot, c.err)
			}
		})
	}
}
