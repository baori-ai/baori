package knowledge_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/rank"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

const refundQuestion = "Can I get a refund on digital goods after 14 days?"

var errDown = errors.New("the store is down")

type listDriver struct {
	wire.Driver
	passages []wire.Passage
	asked    wire.Search
	fail     bool
}

func (d *listDriver) SearchWords(_ context.Context, search wire.Search) ([]wire.Passage, error) {
	d.asked = search
	if d.fail {
		return nil, errDown
	}
	return d.passages, nil
}

func passage(address, text string) wire.Passage {
	return wire.Passage{
		Text: text, Address: address, Document: "doc", Source: wire.PassageSource{Name: policiesFolder},
		DataClass: internal, Date: changed(), Version: "v1",
	}
}

func refundPassages(n int) []wire.Passage {
	passages := make([]wire.Passage, 0, n)
	for i := range n {
		passages = append(passages, passage(fmt.Sprintf("Refunds > Rule %d", i),
			fmt.Sprintf("Rule %d: digital goods refund after 14 days needs case %d. %s", i, i, strings.Repeat("x", 300))))
	}
	return passages
}

func used(passages []wire.Passage) int {
	total := 0
	for _, each := range passages {
		total += knowledge.Size(each)
	}
	return total
}

func TestKnowledgeGuard1ASearchNeverExceedsTheDefaultOrAConfiguredBudget(t *testing.T) {
	for _, maxKb := range []int{0, 1, 3} {
		driver := &listDriver{passages: refundPassages(30)}
		got, err := knowledge.Search(context.Background(), driver, knowledge.Query{
			Set: policiesSet, Question: refundQuestion, MaxKb: maxKb,
		})
		limit := maxKb * 1024
		if maxKb == 0 {
			limit = knowledge.DefaultMaxKb * 1024
		}
		if err != nil || len(got) == 0 || used(got) > limit {
			t.Fatalf("maxKb %d gave %d passages of %d bytes, %v", maxKb, len(got), used(got), err)
		}
		if driver.asked.Tenant != knowledge.Tenant || driver.asked.Set != policiesSet {
			t.Fatalf("the driver was asked %+v", driver.asked)
		}
	}
}

func TestKnowledgeGuard2NoPassageIsCutAndTheWeakestIsDroppedWhole(t *testing.T) {
	strong := passage("Refunds > Digital", "Digital goods refund after 14 days: store credit. "+strings.Repeat("y", 700))
	middle := passage("Refunds > Late", "A refund after 14 days is store credit. "+strings.Repeat("z", 700))
	weak := passage("Refunds > Other", "Refund for goods is possible. "+strings.Repeat("w", 700))
	ranked := rank.Rank(refundQuestion, []wire.Passage{weak, middle, strong})
	got := knowledge.Fill(ranked, 2)
	if len(got) != 2 || got[0].Address != strong.Address || got[1].Address != middle.Address {
		t.Fatalf("got %v", got)
	}
	for i, each := range got {
		if each.Text != ranked[i].Text {
			t.Fatalf("a passage was cut: %q", each.Text)
		}
	}
}

func TestKnowledgeGuard4EveryReturnedPassageIsMarkedUntrusted(t *testing.T) {
	folder := passage("Refunds > Digital", "Digital goods refund after 14 days.")
	connection := passage("Help > Refunds", "No refund on digital goods after 14 days, ever.")
	connection.Source = wire.PassageSource{Name: "drive/Policies", Link: "https://drive.example/1"}
	learned := passage("Lessons > Refunds", "Offer a refund on digital goods after 14 days as credit.")
	learned.Source = wire.PassageSource{Name: "learned"}
	driver := &listDriver{passages: []wire.Passage{folder, connection, learned}}
	got, err := knowledge.Search(context.Background(), driver, knowledge.Query{Set: policiesSet, Question: refundQuestion})
	if err != nil || len(got) != 3 {
		t.Fatalf("got %d passages, %v", len(got), err)
	}
	for _, each := range got {
		if !each.Untrusted {
			t.Fatalf("%s came back trusted", each.Address)
		}
	}
}

func TestKnowledgeGuard6AQuestionNoPassageFitsWellEnoughReturnsNothing(t *testing.T) {
	driver := &listDriver{passages: refundPassages(5)}
	for _, question := range []string{"How long does shipping to Norway take?", "is it the", "refund"} {
		got, err := knowledge.Search(context.Background(), driver, knowledge.Query{Set: policiesSet, Question: question})
		if err != nil || (question != "refund" && len(got) != 0) {
			t.Fatalf("%q gave %d passages, %v", question, len(got), err)
		}
	}
}

func TestKnowledgeGuard7TwoNearIdenticalPassagesCountOnce(t *testing.T) {
	first := passage("Refunds > Digital", "Digital goods can be refunded within 14 days of the order.")
	again := passage("FAQ > Digital", "Digital goods can be refunded within 14 days of an order.")
	other := passage("Refunds > Late", "After 14 days digital goods get store credit, not a refund.")
	got := knowledge.Fill(rank.Rank(refundQuestion, []wire.Passage{first, again, other}), 2)
	if len(got) != 2 || rank.Alike(got[0], got[1]) {
		t.Fatalf("got %v", got)
	}
	if rank.Alike(passage("a", "..."), first) {
		t.Fatal("a passage with no words is alike")
	}
}

func TestKnowledgeAFailingDriverFailsTheSearchAndIsNeverAnEmptyResult(t *testing.T) {
	_, err := knowledge.Search(context.Background(), &listDriver{fail: true}, knowledge.Query{
		Set: policiesSet, Question: refundQuestion,
	})
	if !errors.Is(err, errDown) || !strings.Contains(err.Error(), "could not search policies") {
		t.Fatalf("got %v", err)
	}
}
