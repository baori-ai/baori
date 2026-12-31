package approvers

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

const mailedPeople = `{"format":1,"people":{
	"sara":{"roles":["lead"],"channels":{},"emails":{"mail":"sara@shop.example"},"users":{"shop":"1"}},
	"ann":{"roles":["lead"],"channels":{},"emails":{"mail":"ann@shop.example"},"users":{"shop":"2","egret":"3"}},
	"omar":{"roles":["lead"],"channels":{}}}}`

func TestAC154ASlotReachesItsPeopleAtTheirAddressAndAnAddressNamesNobody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "approvers.json")
	if err := os.WriteFile(path, []byte(mailedPeople), 0o600); err != nil {
		t.Fatal(err)
	}
	file := File{Path: path}
	all, err := file.Mailboxes("lead", "mail")
	want := map[string]Mailbox{
		"sara": {Address: "sara@shop.example", Person: "shop#1"}, "ann": {Address: "ann@shop.example"},
	}
	if err != nil || !maps.Equal(all, want) {
		t.Fatalf("the role reaches %+v (%v), want sara as her one sign-in and ann with none", all, err)
	}
	if one, _ := file.Mailboxes("ann", "mail"); len(one) != 1 {
		t.Errorf("the name ann reaches %+v, want ann alone", one)
	}
	for _, none := range [][2]string{{"", "mail"}, {"lead", "post"}, {"finance", "mail"}} {
		if got, _ := file.Mailboxes(none[0], none[1]); len(got) != 0 {
			t.Errorf("%v reaches %+v, want nobody", none, got)
		}
	}
}

func TestAC154AnAddressIdentifiesNobodyAndABrokenFileReachesNobody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "approvers.json")
	file := File{Path: path}
	if err := os.WriteFile(path, []byte(mailedPeople), 0o600); err != nil {
		t.Fatal(err)
	}
	if who, found, err := file.Lookup("mail", "sara@shop.example"); found || err != nil {
		t.Errorf("an address identified %+v (%v), want nobody", who, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Mailboxes("lead", "mail"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a broken file gave %v, want it named unreadable", err)
	}
}
