---
id: "TD-01M902CQEQ1CFKNRN97XJ0TVA2"
title: "A write that finished right before its step was saved can be repeated after a crash"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "Record the intent of a write before it goes out, and read that record on resume. Related to the worker reconcile debt."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:23:05.903Z"
reopened_at: null
issue: null
closed_reason: "A write is saved done with its answer in one update under an id made of its run and path, so a run that comes back replays the answer and sends nothing; write_replay_test.go and the store conformance suite prove it."
---

## What

## What

runtime/internal/engine

## Fix

An older crash gap, found again in the 4 December Docker test pass. If the guard dies after a write finished and before its step was saved, the resumed run does not know the write happened.
