---
id: "TD-01M7NE1A7PSNM8FAFVSKRX0P5G"
title: "Callbacks that deliver a run's output to an address the caller names"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "runtime/internal/entrywait/entrywait.go"
found_in:
  change: "01M7MPMBCM2785WXAR4ZGSHGY9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T18:59:14.261Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A caller of a way in may now wait for its run's output with `Prefer: wait=<seconds>`, up to the guard's cap of at most 60 seconds (TD-01M75WA7RBS44WP8S8SNSXDWXY, AC-36 to AC-38). A run that takes longer, such as one waiting on an approval, still answers `202` with the run id, and the caller reads the output later through `GET /api/runs/<id>` with the same key. No callback to an address the caller names is built.

## Rating

Follow-up (feature), filed once by ruling at the spec freeze of change 01M7MPMBCM2785WXAR4ZGSHGY9, which names callbacks as follow-up work. A callback needs its own decisions: who may name an address, how the guard signs the call, and how it retries.
