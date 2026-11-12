---
id: "TD-01M75WAA3T1F9T682W9NNS7XRT"
title: "L9 approval channel drivers call the signing package"
kind: "follow-up"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M75RJ5T9SBM8QM2XC7J82AEV"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "d664bbb0-4aab-42a3-8385-e891e464d907"
created_at: "2026-11-11T18:00:58.208Z"
reopened_at: null
issue: null
closed_reason: "L9 Slack approval channel built: runtime/internal/channels verifies answers through the signing package on POST /webhooks/<connection>/answers"
---

## What

runtime/internal/signing verifies Slack signatures and is ready for the L9 channel drivers; the drivers and Slack form-encoded interactivity payloads are not built.
