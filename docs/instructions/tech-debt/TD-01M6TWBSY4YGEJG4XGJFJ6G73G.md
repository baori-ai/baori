---
id: "TD-01M6TWBSY4YGEJG4XGJFJ6G73G"
title: "Schedule catch-up for times missed while the guard was down"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "runtime/internal/scheduler/scheduler.go"
found_in:
  change: "01M6TJ4X618HFMHNTRZMD6V5N6"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6230a64e-fefc-4a5c-92b1-488ed1aa0bb6"
created_at: "2026-11-07T11:30:08.424Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Later work from the entries change. A scheduled time missed while the guard was not looking is skipped and shown in the run list; times before the guard started are unknown to it. Running a missed time later, and a durable store that remembers fired times across restarts, are not built.
