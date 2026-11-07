---
id: "TD-01M6SJG2BWZ9C6Q4KECZD6VHH1"
title: "Runs are lost when baori dev itself restarts"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/memory/memory.go"
found_in:
  change: "01M6SA4J054A0YTSTVKN5Q7YD9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "620df404-ef12-466d-a085-ae73f6a2d49a"
created_at: "2026-11-06T23:18:27.939Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The memory store of the first slice holds runs, so a restart of baori dev loses them. A rebuild does not, since the guard stays up.
