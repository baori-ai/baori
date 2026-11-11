---
id: "TD-01M6TWBR5CF7WSHS7R9W7EWW7J"
title: "Rate limits beyond a fixed window per key per route"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/door/limit.go"
found_in:
  change: "01M6TJ4X618HFMHNTRZMD6V5N6"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6230a64e-fefc-4a5c-92b1-488ed1aa0bb6"
created_at: "2026-11-07T11:30:06.610Z"
reopened_at: null
issue: null
closed_reason: "Built: a token bucket per caller per route with burst, proven by runtime/internal/door/bucket_test.go"
---

## What

## What

Later work from the entries change. The guard counts a fixed window per key per route only. Sliding windows, limits per connection on public routes, and limits shared across guards are not built.
