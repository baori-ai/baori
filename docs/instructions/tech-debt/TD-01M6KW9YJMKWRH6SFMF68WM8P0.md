---
id: "TD-01M6KW9YJMKWRH6SFMF68WM8P0"
title: "A gate's hand-over is stated in its title and tells no team"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/kinds.go"
found_in:
  change: "01M6KQASRX9VZEAGX8FPV87H6R"
  issue: "5"
  stage: "review"
found_by: "paqad-review"
session: "72f62ab0-e813-4109-af29-5acc25450b53"
created_at: "2026-11-04T18:14:26.626Z"
reopened_at: null
issue: null
closed_reason: "Closed by FR-19: a gate's hand-over writes an outbox message to the team and posts a note on the approval channels to each person approvers.json gives that role. Proved by TestTD01M6KW9YJMAC40GateHandoverTellsTheTeam (AC-40)."
---

## What

## What

A gate with `.orHandOver(team)` now reads "otherwise hand it to <team>" (FR-24), and that sentence reaches the plan and the event log. `runGate` in `runtime/internal/engine/kinds.go:166` records the action on `gate.stopped` and stops the run. Nothing tells the team. TD-01M6JTNWJN0YW9KKVY25X2ZBYG covers a failing step, not a gate.

## Follow-up

Deliver the hand-over from the guard or a consumer of `gate.stopped`, with a test. Until then the words state the plan's intent only.
