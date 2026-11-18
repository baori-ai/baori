---
id: "TD-01M7AQ8TP1SJ5C8BKCFR88X0NY"
title: "knowledge:sync plans no re-read when a set's embedding model changes"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/knowledgestep/reread.go"
  - "runtime/internal/knowledge/syncs/syncs.go"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T15:08:58.920Z"
reopened_at: null
issue: null
closed_reason: "Closed by TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46SyncPlansReReadOnModelChange (AC-46), which replaces the pinning test in runtime/internal/knowledge/syncs/reread_test.go, with the AC-47 rollback and AC-48 resumable batch proofs: knowledge:sync keeps one re-read plan row per set in the store, reads the sources into the copy under the new model, shows its cost under the same go-ahead and switches the set in one transaction."
---

## What

The planned re-read of a set whose embedding model changed (`PlanReRead`, `ReReadStep` and `CompleteReRead` in `runtime/internal/engine/knowledgestep/reread.go`) is kept only in the guard's memory and is not reached from `baori knowledge:sync`. A sync after a model change plans no re-read: documents already read in stay unchanged with their old vectors, and a changed document is refused by the store, which keeps each set's vectors to one model (6.11 guard check 12).

## Why it matters

FR-30 and FR-31 ask that a changed model leads to a planned re-read with its cost shown and the same go-ahead, and that the set switches to the new vectors in one step. Today the search side honours a planned re-read, but nothing plans one, and a guard restart forgets one in progress.

## Fix

Keep the re-read state in the store beside the knowledge tables (the set, the model it is read from and to, and the copy name). In the sync service, compare the model a set's stored vectors were made with to the model it is pinned to; when they differ, plan the re-read, read the sources into the copy under the new model, show its cost in the report with the same go-ahead, and complete the switch in one transaction after the apply. Replace the pinning test in `runtime/internal/knowledge/syncs/reread_test.go` with one that proves the re-read.
