---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0N"
title: "create-event retries a 429 with its event id although writes are not retried"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/attempts.go"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T16:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

FR-27 says writes are not retried. create-event carries an idempotency field, so the executor's existing rule for a keyed write retries a 429 or a 502 to 504 with the same event id, as Stripe's keyed writes are. Google answers a repeated id 409 duplicate, which reads as made, so no second event is made; send-message, which has no key, is never retried. Kept by the Stripe precedent rather than changing the executor for every keyed write.

Fix: Decide whether a keyed write that Google rate limits should wait and retry, or fail once.
