package rank_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/rank"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

func said(address, text string) wire.Passage {
	return wire.Passage{Document: "doc", Address: address, Text: text}
}

func TestRankGivesThePassagesThatFitBestFirstAndDropsTheRest(t *testing.T) {
	strong := said("Refunds > Digital", "Digital goods refund after 14 days: store credit.")
	often := said("Refunds > Credit", "Refund digital goods refund after 14 days refund.")
	weak := said("Shipping", "Parcels to Norway take a week.")
	ranked := rank.Rank("Can I refund digital goods after 14 days?", []wire.Passage{weak, strong, often})
	if len(ranked) != 2 || ranked[0].Address != often.Address || ranked[1].Address != strong.Address {
		t.Fatalf("got %v", ranked)
	}
	if *ranked[0].Score != 1 {
		t.Errorf("a passage covering every word scores %v", *ranked[0].Score)
	}
	partial := said("Refunds", "A refund on goods.")
	ranked = rank.Rank("refund digital goods", []wire.Passage{partial, strong})
	if len(ranked) != 2 || ranked[0].Address != strong.Address {
		t.Fatalf("the fuller fit is not first: %v", ranked)
	}
	if rank.Rank("is it the", []wire.Passage{strong}) != nil {
		t.Error("a question of only stop words ranks passages")
	}
}

func TestAlikeCountsTwoPassagesSayingNearlyTheSameOnce(t *testing.T) {
	first := said("a", "Digital goods can be refunded within 14 days of the order.")
	again := said("b", "Digital goods can be refunded within 14 days of an order.")
	other := said("c", "After 14 days digital goods get store credit, not a refund.")
	if !rank.Alike(first, again) || rank.Alike(first, other) || rank.Alike(said("d", "..."), first) {
		t.Fatal("alike is wrong")
	}
}
