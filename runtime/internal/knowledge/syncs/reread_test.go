package syncs_test

import (
	"bytes"
	"context"
	"testing"
)

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYASyncAfterAModelChangePlansNoReRead(t *testing.T) {
	var logs bytes.Buffer
	s := service(&logs)
	set, _ := s.Sets(policiesName)
	set.Embedding = "openai:text-embedding-3-small"
	first, err := s.Plan(context.Background(), policiesName)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if _, err := s.Apply(context.Background(), policiesName, first.Token, true); err != nil {
		t.Fatalf("apply: %v", err)
	}
	set.Embedding = "openai:text-embedding-3-large"
	again, err := s.Plan(context.Background(), policiesName)
	if err != nil {
		t.Fatalf("plan again: %v", err)
	}
	report := again.Report
	if len(report.New)+len(report.Changed)+len(report.Waiting) != 0 || report.Unchanged != 1 {
		t.Fatalf("a changed model planned work: %+v", report)
	}
}
