package channeltest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
)

func TestAC35TheConformanceAssertionsRunOnAnyDriver(t *testing.T) {
	channeltest.Run(t, channeltest.Harness{Driver: slack.NewFake(), Body: slack.Body})
}

type broken struct {
	*slack.Fake
	post bool
}

var errBroken = errors.New("broken")

func (b broken) Post(ctx context.Context, to string, card channels.Card) (string, error) {
	if b.post {
		return "", errBroken
	}
	return b.Fake.Post(ctx, to, card)
}

func (broken) Update(context.Context, string, channels.Card) error { return errBroken }

func (broken) Pressed([]byte) (channels.Press, error) { return channels.Press{}, nil }

func (broken) FieldErrors(map[string]string) []byte { return nil }

func TestAC35ADriverThatBreaksTheContractIsNamed(t *testing.T) {
	cases := []struct {
		name string
		h    channeltest.Harness
		want int
	}{
		{"a post that fails stops the sends", channeltest.Harness{
			Driver: broken{Fake: slack.NewFake(), post: true},
			Body:   slack.Body,
		}, 8},
		{"every call and press wrong", channeltest.Harness{Driver: broken{Fake: slack.NewFake()}, Body: slack.Body}, 8},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := channeltest.Problems(c.h); len(got) != c.want {
				t.Errorf("got %d problems %v, want %d", len(got), got, c.want)
			}
		})
	}
}

func TestAC8TheAddressedCardNamesFromToAndCcInOrder(t *testing.T) {
	card := channeltest.AddressedCard(3)
	labels := []string{}
	for _, row := range card.Addressees {
		labels = append(labels, row.Label)
	}
	if len(labels) != 3 || labels[0] != "From" || labels[1] != "To" || labels[2] != "Cc" ||
		len(card.Addressees[1].Names) != 3 {
		t.Errorf("the rows are %+v", card.Addressees)
	}
}
