package approverstest

import "testing"

func TestShopNamesItsPeopleWithEveryRoleAndNobodyElse(t *testing.T) {
	who, found, err := Shop().Person("sara")
	if !found || err != nil || who.Name != "sara" || len(who.Roles) != 3 {
		t.Errorf("got %+v %v %v, want sara with every role", who, found, err)
	}
	if _, found, _ := Shop().Person("kim"); found {
		t.Error("kim was named, want nobody")
	}
}
