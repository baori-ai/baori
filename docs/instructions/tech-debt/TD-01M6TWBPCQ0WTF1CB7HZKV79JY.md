---
id: "TD-01M6TWBPCQ0WTF1CB7HZKV79JY"
title: "Webhooks and their signing as a way in"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/entries/ways.ts"
found_in:
  change: "01M6TJ4X618HFMHNTRZMD6V5N6"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6230a64e-fefc-4a5c-92b1-488ed1aa0bb6"
created_at: "2026-11-07T11:30:04.796Z"
reopened_at: null
issue: null
closed_reason: "Built: entry.webhook(source, Agent).signedWith(connection) with stripe, slack and hmac-sha256 schemes, proven by runtime/internal/signing/signing_test.go, runtime/internal/server/webhook_test.go and test/entries-acceptance.test.ts"
---

## What

## What

Later work from the entries change (decision 46, step 5). The manifest keeps accepting webhook kinds and only warns; entries/ refuses them as later work. A webhook way in needs a signature check per provider, a replay window and the system actor named after the source.
