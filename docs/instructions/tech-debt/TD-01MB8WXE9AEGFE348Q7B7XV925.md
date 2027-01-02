---
id: "TD-01MB8WXE9AEGFE348Q7B7XV925"
title: "A second guard on one store can take up a knowledge sync that is still running"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/knowledge/syncs/resume.go"
found_in:
  change: "01MB879AMNYRFANMV0HW81BQHZ"
  issue: "199"
  stage: "development"
found_by: "paqad-development"
session: "7ca487cc-502d-4921-b4d9-552e017b8927"
created_at: "2027-01-01T15:11:55.628Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

A knowledge sync run holds no lease. A guard that finds a run marked as running takes it up (`takeUp` in `runtime/internal/knowledge/syncs/resume.go`), and only the guard's own process is asked whether it is at work on it. A second guard on the same store can therefore take up a sync that the first guard is still running, and both read and write the same set.

Two guards on one store are not supported today, and it was so before change 01MB879AMNYRFANMV0HW81BQHZ (issue 189). That change made the restart right inside one process only.

## Fix

Give a sync run a lease in the store, as runs of an agent have, that the working guard renews. Another guard takes the run up only when the lease has ended.
