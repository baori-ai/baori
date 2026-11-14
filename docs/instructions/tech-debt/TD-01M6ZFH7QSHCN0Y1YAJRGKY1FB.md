---
id: "TD-01M6ZFH7QSHCN0Y1YAJRGKY1FB"
title: "A step declared as a read that writes still runs after a skipped approval"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/skip.go"
  - "runtime/internal/engine/skip_open_routes_test.go"
found_in:
  change: "01M6ZF2X4J0QWKDXHYKVDCWEK8"
  issue: null
  stage: "documentation_sync"
found_by: "orchestrator"
session: "9d2620ea-43ca-487d-8a5a-304063cc52c8"
created_at: "2026-11-09T06:22:07.064Z"
reopened_at: null
issue: null
closed_reason: "Closed for live mode, which the guard owns (hardening sweep 2, FR-8, ruling D-01M7B22S36V39G5K791NNEME73): a step declared as a read whose tool tools.json pins as a write is refused at load and at the call through engine/grant. The fakes-only code-tool route is accepted. Tests: TestAC13InLiveModeAToolPinnedAsAWriteAndPlannedAsAReadIsRefusedAndNothingIsSent, TestTD01M6ZFH7QSAReadPinnedAsAWriteIsRefusedAtLoad, TestOpenRouteOnFakesOnlyAPlainStepMisdeclaredAsAReadRuns."
---

## What

A plain step declared `access: read` that in fact writes still runs after an approval is skipped, in fakes and live mode alike. The guard holds writes to the approvals around them, but it learns that a step writes only from its declaration, so a misdeclared step passes as a read. `TestOpenRouteOnFakesOnlyAPlainStepMisdeclaredAsAReadRuns` in `runtime/internal/engine/skip_open_routes_test.go` pins it on fakes, the one mode left open after the resolution below: after a skip, a `sneak` step declared as a read sends 9999900 cents.

It is the one route of TD-01M6PS23KMSZ2X5NFE6V9VJV53 that D-01M6ZF33EQJEYSTNWR43H4FD3N left open: a guard check reading data cannot tell it from a real read.

## Why it matters

RL-5359 says a tool with no `access` is a read and may not have side effects, but nothing at run time holds a tool to that. Before live money, a write that is declared as a read reaches the provider with nobody asked.

## Follow-up

Hold a read to having no effect where it runs: the sandbox step, or a connector that refuses writes for a tool declared as a read.

## Resolution

By the owner's ruling D-01M7B22S36V39G5K791NNEME73 this closes for live mode. In live mode `Engine.Check` refuses at load a connector tool step declared as a read whose tool the pins in tools.json declare a write (`grant.ReadPinnedAsWrite`), and the call keeps refusing a step whose access differs from the compiled tool (`grant.Tool`), so nothing is sent. Named tests: `TestAC13InLiveModeAToolPinnedAsAWriteAndPlannedAsAReadIsRefusedAndNothingIsSent` (runtime/internal/engine/connector_tools_test.go) and `TestTD01M6ZFH7QSAReadPinnedAsAWriteIsRefusedAtLoad` (runtime/internal/engine/grant/tools_test.go).

The fakes-only route is accepted: a project's own code tool declared as a read still runs on fakes, since the sealed child has no network and no live driver, so it reaches nothing real. `TestOpenRouteOnFakesOnlyAPlainStepMisdeclaredAsAReadRuns` (runtime/internal/engine/skip_open_routes_test.go) pins it.
