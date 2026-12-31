package drivercommon_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
)

const (
	shop    = "shop"
	plainID = "plain"
	hereID  = "here"
)

// @obligation AC-42 AC-43
func TestTheApplicationJoinsTheDigestAsItsOwnPartAtTheSameLength(t *testing.T) {
	here := drivers.LocationRef{ID: hereID}
	id := func(application, name string) string {
		return drivercommon.EnvironmentID(here, drivers.Environment{
			Company: company, Name: name, Application: application,
		}, 12)
	}
	if got := id("", "production"); got != "baori-acme-production-b27d9282" {
		t.Errorf("AC-42 with no application the id is %q", got)
	}
	if named := id(shop, "production"); named == id("", "production") || len(named) != len(id("", "production")) {
		t.Errorf("AC-43 with an application the id is %q", named)
	}
	if left, right := id("a-b", "c"), id("a", "b-c"); left[len(left)-8:] == right[len(right)-8:] {
		t.Errorf("AC-43 a-b with c and a with b-c share the digest of %q", left)
	}
	bare := drivercommon.ShortEnvironmentID(here, drivers.Environment{Company: "&", Name: "Production"}, 6)
	if !strings.HasPrefix(bare, "baori-produc-") {
		t.Errorf("a company with nothing left took a place in %q", bare)
	}
}

// @obligation AC-44
func TestTwoOwnersNeverShareATag(t *testing.T) {
	plain, scoped, other := drivercommon.OwnerTag(shop), drivercommon.OwnerTag("@acme/shop"),
		drivercommon.OwnerTag("@acme.shop")
	if plain != shop || !strings.HasPrefix(scoped, "acme-shop-") || scoped == other || drivercommon.OwnerTag("") != "" {
		t.Errorf("the tags are %q, %q and %q", plain, scoped, other)
	}
	if long := drivercommon.OwnerTag(strings.Repeat("a", 64)); len(long) > 63 {
		t.Errorf("a long owner's tag has %d characters", len(long))
	}
}

func ownedItem(id, owner, project string) drivers.Item {
	return drivers.Item{Tags: map[string]string{
		drivercommon.TagEnvironment: id, drivercommon.TagOwner: owner, drivercommon.TagProject: project,
	}}
}

type settleCase struct {
	name    string
	held    []drivers.Item
	asked   drivers.Environment
	want    error
	id      string
	claims  bool
	ownedBy string
}

func settleCases() []settleCase {
	unowned := []drivers.Item{ownedItem(plainID, "", ""), ownedItem("", shop, shop)}
	return []settleCase{
		{name: "nothing there", asked: drivers.Environment{Application: shop}, id: "plain-shop", ownedBy: shop},
		{
			name: "two owners", held: []drivers.Item{ownedItem(plainID, shop, ""), ownedItem(plainID, "desk", "")},
			asked: drivers.Environment{Project: shop}, want: drivers.ErrOtherOwner,
		},
		{
			name: "the project's own under a later name", held: []drivers.Item{ownedItem(plainID, shop, shop)},
			asked: drivers.Environment{Application: "late", Project: shop}, id: plainID, ownedBy: shop,
		},
		{
			name: "the project's own with its name forgotten", asked: drivers.Environment{Project: shop},
			held: []drivers.Item{ownedItem("other", "x", "y"), ownedItem("plain-own", "own", shop)},
			want: drivers.ErrOtherOwner,
		},
		{
			name: "an application of another project", held: []drivers.Item{ownedItem("plain-own", "own", "desk")},
			asked: drivers.Environment{Project: shop}, id: plainID, ownedBy: shop,
		},
		{name: "no owner", held: unowned, asked: drivers.Environment{Project: shop}, want: drivers.ErrUnclaimed},
		{
			name: "a claim", held: unowned, asked: drivers.Environment{Project: shop, Claim: true}, id: plainID,
			claims: true, ownedBy: shop,
		},
		{
			name: "a kept id with no owner", held: unowned, id: plainID,
			asked: drivers.Environment{Application: shop, Attached: plainID},
		},
	}
}

// @obligation AC-44
func TestSettleSaysWhoseAnEnvironmentIsBeforeAnyWrite(t *testing.T) {
	idOf := func(e drivers.Environment) string { return strings.TrimSuffix("plain-"+e.Application, "-") }
	for _, c := range settleCases() {
		got, err := drivercommon.Settle(c.held, c.asked, idOf)
		if !errors.Is(err, c.want) || got.ID != c.id || got.Claim != c.claims ||
			drivercommon.OwnerTags(got.Environment)[drivercommon.TagOwner] != c.ownedBy {
			t.Errorf("AC-44 %s gave %+v and %v", c.name, got, err)
		}
	}
	if !drivercommon.IsOwnerTag(drivercommon.TagProject) || drivercommon.IsOwnerTag(drivercommon.TagCompany) {
		t.Error("AC-44 the tags that say whose an environment is are the owner and the project alone")
	}
}

func TestSettlingWithNamesGivesTheNamesOfTheSettledIDAndPassesAFailureOn(t *testing.T) {
	here := drivers.LocationRef{ID: hereID}
	environment := drivers.Environment{Company: company, Name: "production", Application: shop}
	broken := errors.New("no name fits")
	naming := drivercommon.Naming[string]{
		ID: func(at drivers.LocationRef, one drivers.Environment) string {
			return drivercommon.EnvironmentID(at, one, 12)
		},
		Names: func(ref drivers.EnvironmentRef) (string, error) { return "names of " + ref.ID, nil },
	}
	settled, names, err := drivercommon.SettleNamed(nil, here, environment, naming)
	if err != nil || names != "names of "+settled.ID || settled.ID != naming.ID(here, environment) {
		t.Errorf("settling gave %+v, %q, %v", settled, names, err)
	}
	taken := []drivers.Item{{Kind: "network", Tags: map[string]string{
		drivercommon.TagEnvironment: settled.ID, drivercommon.TagOwner: "another", drivercommon.TagProject: "another",
	}}}
	if _, names, err := drivercommon.SettleNamed(taken, here, environment, naming); err == nil || names != "" {
		t.Errorf("an environment of another application gave %q, %v", names, err)
	}
	naming.Names = func(drivers.EnvironmentRef) (string, error) { return "", broken }
	if _, _, err := drivercommon.SettleNamed(nil, here, environment, naming); !errors.Is(err, broken) {
		t.Errorf("a name that does not fit gave %v", err)
	}
}
