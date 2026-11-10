---
id: "TD-01M72PCS3N0KN4EEN80WCRY85J"
title: "Not-JSON 200 answers release their reservation instead of settling at most cost"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/modelcall/budget.go"
  - "runtime/internal/models/anthropic/stream.go"
  - "runtime/internal/models/chat/stream.go"
found_in:
  change: "01M72AH8DYQ78FHDGAHXGMEDC9"
  issue: "21"
  stage: "review"
found_by: "paqad-review"
session: "6225ad57-c2d2-41d1-afaf-57c10a9c1ffc"
created_at: "2026-11-10T12:19:44.345Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A provider answer (or stream frame) that is not JSON is classed transient with no usage, so modelcall.settle releases the reservation (billed 0) although the provider may have billed the call, most clearly for a stream that broke after text arrived. Same pattern pre-dates this change in the Anthropic adapter's non-stream decode. Safer: treat a not-JSON body after a 200 like a broken stream (settle at most cost as an estimate).
