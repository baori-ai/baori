---
id: "TD-01M75WA9GXY3DEDHNY4TN1RQQT"
title: "One signing secret per connection, no rotation overlap"
kind: "gap"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M75RJ5T9SBM8QM2XC7J82AEV"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "d664bbb0-4aab-42a3-8385-e891e464d907"
created_at: "2026-11-11T18:00:57.602Z"
reopened_at: null
issue: null
closed_reason: "A connection's <KEY>_PREVIOUS verifies beside its secret until <KEY>_PREVIOUS_UNTIL, every scheme, doctor warns; proven by TestAC41TD01M75WA9GXADeliverySignedWithTheReplacedSecretPassesDuringTheRotationAndFailsAfter and TestAC41PreviousSigningSecretAcceptedDuringRotation (AC-41)"
---

## What

A connection holds one signing secret. Rotating it refuses deliveries signed with the old secret until the sender switches; an overlap window with two active secrets is not built.
