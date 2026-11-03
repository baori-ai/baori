package plan

import "testing"

func TestStepTitle(t *testing.T) {
	s := Step{ID: "a", Title: "Refund"}
	if s.Title != "Refund" {
		t.Fatalf("got %q", s.Title)
	}
}
