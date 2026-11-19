package loop

import "testing"

func TestAC3AnActionIDIsTheSameForTheSameRunLoopItemAndStep(t *testing.T) {
	first := ActionID("run_1", "orders/o-7.create")
	if first != ActionID("run_1", "orders/o-7.create") || len(first) != len("op_")+2*actionSize {
		t.Fatalf("the action id %q is not stable", first)
	}
	for _, other := range []string{
		ActionID("run_2", "orders/o-7.create"), ActionID("run_1", "orders/o-8.create"),
		ActionID("run_1", "orders/o-7.notify"),
	} {
		if other == first {
			t.Errorf("two actions share the id %q", first)
		}
	}
	if !Inside("orders/o-7.create") || Inside("orders.create") {
		t.Error("a loop item path is not told from a plain step path")
	}
}
