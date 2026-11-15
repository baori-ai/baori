package teams

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	tenant      = "11111111-2222-3333-4444-555555555555"
	otherOrg    = "99999999-2222-3333-4444-555555555555"
	saraAAD     = "0b1c2d3e-0000-4000-8000-00000000a001"
	botApp      = "fake-app-id"
	declared    = "smba.trafficmanager.net"
	teamsGuest  = "29:1guest"
	approvalOne = "apr_1"
)

var errHost = errors.New("the host is refused")

func reach(host string) error {
	if host == declared {
		return nil
	}
	return errHost
}

func newFake(t *testing.T) *Fake {
	t.Helper()
	fake, err := NewFake(FakeOptions{Tenant: tenant, Reach: reach})
	if err != nil {
		t.Fatal(err)
	}
	return fake
}

func TestAC36TheTeamsFakePassesTheDriverConformance(t *testing.T) {
	fake := newFake(t)
	channeltest.Run(t, channeltest.Harness{Driver: fake, Body: fake.Body})
}

func TestTheTeamsFakeRecordsEveryCallItReceives(t *testing.T) {
	fake := newFake(t)
	ctx := context.Background()
	ref, _ := fake.Post(ctx, "19:refund@thread.tacv2", channeltest.Card())
	_ = fake.Update(ctx, ref, channeltest.Card())
	_ = fake.Reply(ctx, ref, "Reminder")
	_ = fake.Ephemeral(ctx, ref, saraAAD, "No")
	_ = fake.OpenChange(ctx, teamsGuest, channeltest.Card())
	got := []string{}
	for _, sent := range fake.Sent() {
		got = append(got, sent.Method)
	}
	if strings.Join(got, " ") != "post update reply personal form" || ref != fakeThread+";messageid=1793714400001" {
		t.Fatalf("got %v %s", got, ref)
	}
	if !strings.Contains(string(fake.Sent()[1].Body), `"id":"1793714400001"`) {
		t.Errorf("got %s, want the card's first message replaced", fake.Sent()[1].Body)
	}
	personal := fake.Sent()[3]
	if personal.User != saraAAD || !strings.Contains(string(personal.Body), `"members":[{"id":"`+saraAAD+`"}]`) {
		t.Errorf("got %+v, want a message to the person alone", personal)
	}
	if !strings.Contains(string(fake.Sent()[4].Body), `"task/fetch"`) {
		t.Errorf("got %s, want the change button", fake.Sent()[4].Body)
	}
}

func TestTheTeamsFakeFailsThePostsATestSets(t *testing.T) {
	fake := newFake(t)
	gone := &channels.SendError{Reason: "unauthorized", Permanent: true}
	fake.FailPosts(gone)
	if _, err := fake.Post(context.Background(), "19:x", channeltest.Card()); !errors.Is(err, gone) {
		t.Fatalf("got %v, want the failure set", err)
	}
	if ref, err := fake.Post(context.Background(), "19:x", channeltest.Card()); err != nil || ref == "" {
		t.Fatalf("got %q %v, want the next post sent", ref, err)
	}
}

func TestAC37AFixtureCarriesATokenThatVerifiesForTheAppIDOnly(t *testing.T) {
	fake := newFake(t)
	at := time.Unix(1793714400, 0)
	press := channels.Press{Kind: channels.PressApprove, User: saraAAD, Approval: approvalOne, Revision: 1}
	header, body := fake.Fixture(press, botApp, at)
	check := func(appID string) error {
		return signing.Verify(signing.Request{
			Scheme: signing.SchemeTeams, Secret: appID, Header: header, Body: body, Now: at, Keys: fake.Keys,
		})
	}
	if err := check(botApp); err != nil {
		t.Fatalf("got %v, want the fixture verified", err)
	}
	if err := check("another-bot"); !errors.Is(err, signing.ErrRefused) {
		t.Errorf("got %v, want a token for another bot refused", err)
	}
	if _, err := fake.Keys("other-kid"); !errors.Is(err, ErrNoKey) {
		t.Errorf("got %v, want an unknown key id refused", err)
	}
}

func TestAFakeTakesTheKeyItIsGiven(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, fakeKeySize)
	if err != nil {
		t.Fatal(err)
	}
	fake, err := NewFake(FakeOptions{Key: key})
	if err != nil || fake.key != key {
		t.Fatalf("got %v, want the key given", err)
	}
	if header := fake.Token(botApp, time.Unix(1, 0), FakeService); header.Get("Authorization") == "" {
		t.Error("got no token, want one")
	}
}
