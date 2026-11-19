package plan_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAc19TheCoveragePlanDecodesAnEachAndAReduceWithTheirItemKeyAndStart(t *testing.T) {
	p := decodeCoverage(t)
	each := findStep(t, p, "perItem")
	if each.Kind != plan.KindEach || each.ItemKey != "sku" || len(each.Steps) != 1 {
		t.Errorf("the each step: got %+v", each)
	}
	tally := findStep(t, p, "tally")
	if tally.Kind != plan.KindReduce || tally.ItemKey != "" || !strings.Contains(string(tally.Start), `"total": 0`) {
		t.Errorf("the reduce step: got kind %q, key %q, start %s", tally.Kind, tally.ItemKey, tally.Start)
	}
	if !plan.Known(plan.KindReduce) {
		t.Error("reduce must be a known kind")
	}
}

func TestAc20ALaneCountOnAReduceIsRefusedByTheSchemaAndTheReader(t *testing.T) {
	step := `{"id":"tally","kind":"reduce","reads":["input.lines"],"concurrency":2,"steps":[{"id":"add","kind":"code"}]}`
	if err := plan.Validate([]byte(planWith(step))); err == nil {
		t.Error("the schema must refuse a lane count on a reduce")
	}
	_, err := plan.Decode(strings.NewReader(planWith(step)))
	if !errors.Is(err, plan.ErrLoop) || !strings.Contains(err.Error(), "step tally goes through its list in order") {
		t.Errorf("got %v, want ErrLoop naming the step", err)
	}
	inner := planWith(`{"id":"g","kind":"sequence","steps":[` + step + `]}`)
	if _, err := plan.Decode(strings.NewReader(inner)); !errors.Is(err, plan.ErrLoop) {
		t.Errorf("a nested reduce with a lane count must be refused, got %v", err)
	}
}

func TestAc19TheSchemaRefusesABadItemKeyAndTakesAReadToolAsTheList(t *testing.T) {
	bad := `{"id":"l","kind":"each","itemKey":"a.b","steps":[{"id":"x","kind":"code"}]}`
	if err := plan.Validate([]byte(planWith(bad))); err == nil {
		t.Error("an item key that is not a field name must be refused")
	}
	viaTool := `{"id":"l","kind":"each","tool":"shop/list-orders","steps":[{"id":"x","kind":"code"}]}`
	if err := plan.Validate([]byte(planWith(viaTool))); err != nil {
		t.Errorf("an each over a read tool must pass: %v", err)
	}
	if _, err := plan.Decode(strings.NewReader(planWith(viaTool))); err != nil {
		t.Errorf("decoding an each over a read tool: %v", err)
	}
}
