package slack

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

func TestAC35TheFakePassesTheDriverConformance(t *testing.T) {
	channeltest.Run(t, channeltest.Harness{Driver: NewFake(), Body: Body})
}

func TestAC29TheFakeRecordsEveryCallItReceives(t *testing.T) {
	fake := NewFake()
	ctx := context.Background()
	ref, _ := fake.Post(ctx, "#refund-approvals", channeltest.Card())
	_ = fake.Update(ctx, ref, channeltest.Card())
	_ = fake.Reply(ctx, ref, "Reminder")
	_ = fake.Ephemeral(ctx, ref, "U09", "No")
	_ = fake.OpenChange(ctx, "t1", channeltest.Card())
	got := []string{}
	for _, sent := range fake.Sent() {
		got = append(got, sent.Method)
	}
	want := "chat.postMessage chat.update chat.postMessage chat.postEphemeral views.open"
	if strings.Join(got, " ") != want || ref != "C0FAKE:1793714400.000001" {
		t.Errorf("got %v %s, want %s", got, ref, want)
	}
	if !strings.Contains(string(fake.Sent()[2].Body), `"thread_ts":"1793714400.000001"`) {
		t.Errorf("AC-11: got %s, want the reply in the card's thread", fake.Sent()[2].Body)
	}
	if fake.Sent()[3].User != "U09" || !strings.Contains(string(fake.Sent()[3].Body), `"user":"U09"`) {
		t.Errorf("AC-40: got %+v, want a reply only the presser sees", fake.Sent()[3])
	}
}

func TestAC34TheFakeFailsAsSet(t *testing.T) {
	fake := NewFake()
	limited := &channels.SendError{Reason: "ratelimited", RetryAfter: time.Second}
	fake.FailPosts(limited)
	if _, err := fake.Post(context.Background(), "#x", channeltest.Card()); !errors.Is(err, limited) {
		t.Errorf("got %v, want the failure set", err)
	}
	fake.ExpireTriggers()
	if err := fake.OpenChange(context.Background(), "t1", channeltest.Card()); err == nil {
		t.Error("got the modal open, want the trigger expired")
	}
	if fake.FieldErrors(map[string]string{"a": "b"}) == nil {
		t.Error("got no field errors")
	}
}

func TestAC15AFixturePressIsSignedAsSlackSignsIt(t *testing.T) {
	at := time.Unix(1793714400, 0)
	header, body := NewFake().Fixture(channels.Press{
		Kind: channels.PressApprove, User: "U01", Approval: "apr_1",
		Revision: 1,
	}, "s3cret", at)
	verify := func(secret string) error {
		return signing.Verify(signing.Request{
			Scheme: signing.SchemeSlack, Secret: secret, Header: header, Body: body,
			Now: at,
		})
	}
	if err := verify("s3cret"); err != nil {
		t.Errorf("got %v, want it verified", err)
	}
	if err := verify("other"); err == nil {
		t.Error("got it verified with another secret")
	}
}
