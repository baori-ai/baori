---
id: "TD-01M77BT3GQEHGDQKMHFVDBCZNC"
title: "High-risk approvals need identity re-confirmation after sign-in"
kind: "follow-up"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M778JVM53HGXA10T5MRD83RG"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T07:50:58.818Z"
reopened_at: null
issue: null
closed_reason: "High-risk approvals need a fresh sign-in in live mode: TestTD01M77BT3GQAc29HighRiskApprovalWithoutReconfirmationRefused (AC-29) in runtime/internal/server/reconfirm_test.go answers with a sign-in one second past the window and is refused 403 with the sign-in asked, then at the window and is taken; TestTD01M77BT3GQAc29AnOperatorKeyAloneIsRefusedLiveAndFakesKeepTheDevKey and TestTD01M77BT3GQAc29AHighRiskSignInIsTakenWithinItsWindowOnly in runtime/internal/engine/reconfirm_test.go prove the operator key, the per-issuer window and one second either side, with AC-30 to AC-35 proven beside them."
---

## What

## What

A high-risk approval is answered on the console run page only, and a channel answer to one is refused. Re-confirming the identity of the person who answers a high-risk approval waits for the sign-in package.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
