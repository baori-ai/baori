---
id: "TD-01M77BT3Z7N42MJQVF5GQ5R8T3"
title: "Console approval answers skip eligibility and starter checks"
kind: "gap"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M778JVM53HGXA10T5MRD83RG"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T07:50:59.282Z"
reopened_at: null
issue: null
closed_reason: "Console and API answers look the typed name up in approvers.json and go through the engine's one judge check with Slack (hardening sweep 2, FR-1). Tests: TestAC1AndAC3AConsoleAnswerMeetsTheSameRoleAndStarterCheckAsSlack, TestAC1AndAC3AnAPIAnswerMeetsTheSameRoleAndStarterCheckAsSlack, TestAC1AndAC3ASlackPressMeetsTheSameRoleAndStarterCheck."
---

## What

Console answers stay unverified names: role eligibility and refusal of the run starter apply only to answers that carry a verified identity, Slack answers through config/approvers.ts today. Once the sign-in package exists, the console answer path should carry a verified identity so the same checks reach it.

## Resolution

The owner ruled (D-01M7B3CJ7DYGMXQZ64G38HXHNJ) that the console gets the full check everywhere. `Engine.Answer` looks the typed name up in approvers.json and calls the same `judge` as `AnswerVerified`; an ineligible name or the run's starter is refused with 403 and recorded as `approval.answer_refused` with the channel and the name. Named tests: `TestAC1AndAC3AConsoleAnswerMeetsTheSameRoleAndStarterCheckAsSlack`, `TestAC1AndAC3AnAPIAnswerMeetsTheSameRoleAndStarterCheckAsSlack`, `TestAC1AndAC3ASlackPressMeetsTheSameRoleAndStarterCheck` and `TestAC47ARefusedConsoleAnswerRecordsTheChannelWhoAnsweredAndWhen` (runtime/internal/server/console_check_test.go).
