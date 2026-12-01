---
id: "TD-01M78JRK7D7DTW6N4B8BVQ41AN"
title: "Knowledge guard check 15 with model shaping on waits for run 2"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/knowledge/conformance/guard_rest.go"
found_in:
  change: "01M782SV179QV8CM8S85ARHES9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "2dfde981-3b19-4b31-aa01-b9798ec96432"
created_at: "2026-11-12T19:11:43.830Z"
reopened_at: null
issue: null
closed_reason: "Closed by the test 'check 15 holds with shaping on' in test/memory-knowledge-guard-acceptance.test.ts (AC-41), which runs subtest 15 of the knowledge conformance guard with model shaping on (runtime/internal/knowledge/conformance, shapedByModel): the output fits the budget, is marked shaped, lists its sources and keeps the originals in the run record, beside the shaping-off proof."
---

## What

Section 6.11 guard check 15 is proven in run 1 with model shaping switched off only (decision D-01M783Q9DC40DKG99XKK07WZPD): the output is the original passages, inside the budget, each with its source. Shaping by a model belongs to run 2. The test "tech debt TD-01M78JRK7D7DTW6N4B8BVQ41AN" in test/memory-knowledge-guard-acceptance.test.ts pins today's behaviour.

## Why it matters

With shaping on, the guard must still keep the output inside the budget, mark it as shaped, list its sources and keep the original passages in the run record. None of that is proven until shaping exists.

## Fix

In run 2, add shaping by a model to knowledgestep and turn subtest 15 of runtime/internal/knowledge/conformance into the full check with the switch on.
