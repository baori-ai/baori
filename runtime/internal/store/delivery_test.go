package store_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestADeliveryIDIsStableForARunAndAddressAndDiffersForAnyOther(t *testing.T) {
	id := store.DeliveryID("run-a", "orders")
	if !strings.HasPrefix(id, "dlv_") || len(id) != len("dlv_")+32 || id != store.DeliveryID("run-a", "orders") {
		t.Fatalf("the delivery id %q is not dlv_ and 32 hex, the same on every call", id)
	}
	if id == store.DeliveryID("run-b", "orders") || id == store.DeliveryID("run-a", "billing") {
		t.Errorf("another run or address gave the same delivery id %q", id)
	}
}

func TestARunStartsWithADeliveryOnlyWhenTheCallerPickedAnAddress(t *testing.T) {
	if store.NewDelivery("run-a", "") != nil {
		t.Error("a run with no address picked starts with a delivery")
	}
	made := store.NewDelivery("run-a", "orders")
	if made == nil || made.Address != "orders" || made.ID != store.DeliveryID("run-a", "orders") || made.State != "" ||
		made.Attempts != 0 {
		t.Fatalf("a run that picked orders starts with %+v, want the address and its id, not yet pending", made)
	}
	data, err := json.Marshal(store.Run{ID: "run-a"})
	if err != nil || strings.Contains(string(data), "delivery") {
		t.Errorf("a run with no delivery encodes as %s, %v, want no delivery key", data, err)
	}
}
