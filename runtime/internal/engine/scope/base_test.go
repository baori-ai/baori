package scope_test

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
)

// The keys the base tests set.
const (
	inputKey = "input"
	orderKey = "order"
)

func TestARunScopeIsSlimWithNoBase(t *testing.T) {
	s := scope.New("ticket", nil)
	s.Set(orderKey, 40.0, false)
	base, own := s.Slim()
	if base != nil || !maps.Equal(own, map[string]any{inputKey: "ticket", orderKey: 40.0}) {
		t.Fatalf("got base %v and own %v, want no base and every value", base, own)
	}
}

func TestTheItemsOfOneLoopPassShareOneBase(t *testing.T) {
	s := scope.New("ticket", nil)
	first, second := s.Child(), s.Child()
	firstBase, _ := first.Slim()
	secondBase, _ := second.Slim()
	if firstBase == nil || firstBase != secondBase {
		t.Fatal("two items of one pass did not share one base")
	}
	s.Set(orderKey, 40.0, false)
	laterBase, _ := s.Child().Slim()
	if laterBase == firstBase {
		t.Fatal("an item after a set shared the base made before it")
	}
	if got := laterBase.Joined(nil); got[orderKey] != 40.0 {
		t.Fatalf("the later base is %v, want the order in it", got)
	}
}

func TestAnItemCarriesOnlyWhatItSetOverItsBase(t *testing.T) {
	s := scope.New("ticket", nil)
	s.Set(orderKey, 40.0, false)
	item := s.Child()
	item.Set("line", "a", false)
	base, own := item.Slim()
	if !maps.Equal(own, map[string]any{"line": "a"}) {
		t.Fatalf("the item carries %v, want only its own line", own)
	}
	joined := base.Joined(own)
	if !maps.Equal(joined, map[string]any{inputKey: "ticket", orderKey: 40.0, "line": "a"}) {
		t.Fatalf("joined is %v", joined)
	}
	if _, found := s.Lookup("line"); found {
		t.Fatal("what the item set reached the loop's scope")
	}
}

func TestABaseDigestIsTheSHA256OfItsText(t *testing.T) {
	base, _ := scope.New(map[string]any{"id": "a"}, nil).Child().Slim()
	digest, size, err := base.Digest()
	if err != nil {
		t.Fatal(err)
	}
	text, again, err := base.Text()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(text)
	if digest != again || digest != hex.EncodeToString(sum[:]) || size != len(text) {
		t.Fatalf("digest %s size %d, text %s digest %s", digest, size, text, again)
	}
	if second, _, _ := base.Digest(); second != digest {
		t.Fatalf("the digest changed from %s to %s", digest, second)
	}
}

func TestABaseThatCannotBeWrittenAsJSONGivesTheError(t *testing.T) {
	base, _ := scope.New(func() {}, nil).Child().Slim()
	if _, _, err := base.Digest(); err == nil {
		t.Fatal("a base holding a function gave a digest")
	}
	if _, _, err := base.Text(); err == nil {
		t.Fatal("a base holding a function gave its text")
	}
}
