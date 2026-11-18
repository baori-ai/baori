---
id: "TD-01M7Q6DES2ZTJH8C3AWN435RVV"
title: "Scheduled sync overlap and lock are per process, so guard wakes can sync one set twice at once"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/knowledge/syncs/scheduled.go"
  - "runtime/internal/server/schedule.go"
found_in:
  change: "01M7Q30BH1NRF4DB1YE7SKVAWK"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-18T11:24:32.390Z"
reopened_at: null
issue: null
closed_reason: "Change 01M7Q85NN9S2J65NVHKXS7M45C: a scheduled sync holds its set's store lease and Running reads it; proven by TestAC120TwoGuardsOnOneStoreNeverSyncOneSetAtOnce."
---

## What

## What

Scheduled knowledge sync overlap and its lock are in memory per process (knowledge/syncs/scheduled.go Running and lock). Under --wakes eventbridge every scheduled sync runs in its own guard wake process, so StillGoing for a sync route is always false and two wake processes, or a wake and a serve-side sync, can sync one set at once. AC-85's overlap is proven only at handler level with a fake starter (internal/wakes/handle_test.go:175).

## Fix

Hold the sync of a set under a store-level lease (scope sync, key the set) with an expiry, and read that lease in StillGoing.
