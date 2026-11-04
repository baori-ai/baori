---
id: "TD-01M6JTM96QTT47X27K2GESYGD2"
title: "A gate that cannot be evaluated inside an optional sub-agent does not stop the plan"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:53.609Z"
reopened_at: null
issue: null
closed_reason: "Closed by 98f22c8: the owner decided (D-01M6JTY1Y34QJX3YMGMC2P7176) that a gate that cannot be evaluated fails the run wherever it sits, as an exception to FR-6."
---

## What
A gate that cannot be evaluated fails the run only at its own level. Inside a sub-agent line with `.optional()` or `.orContinue()` the failed gate fails the sub-agent, and the optional line carries the plan on: `runtime/internal/engine/step.go:194` (`afterFailure`) sees an agent step, and :202 continues. A compiled plan does this: `.step(GatedCheck).optional().step(ManualRefund)` with `.stopUnless` inside GatedCheck, /condition answering `{}` or `{"result":null}`: gate failed, agent failed, manualRefund sent, run completed. The same plan with `{"result":false}` stops. A plain write therefore goes out when the gate gave no answer, and does not when it said no. The decision text at docs/decisions-during-build.md:393 says nothing carries the plan past such a gate.

## Why it is not a fix for this change
FOR THE OWNER. Nothing a person was asked to approve goes out: a write that names an approval is still held. An optional sub-agent can be read as the author accepting its failure, so either reading is defensible. If the gate rule should hold across a sub-agent, carry a "gate could not be evaluated" flag on the failed result, as `Unreachable` is carried in `groupResult` (runtime/internal/engine/kinds.go:212).
