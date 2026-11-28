---
id: "TD-01M8H7NHKVNHX3548DN2NFAP8X"
title: "No owner resend of a delivery after its final failure"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/delivery/handler.go"
found_in:
  change: "01M8H38H04P9R43F3F1S7BHCNW"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7ce4de06-d417-4eea-9dfb-aea80fc3edb4"
created_at: "2026-11-28T14:06:41.238Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8HT3D7RWRDKE506V8H6E9JV. runtime/internal/delivery/resend.go adds Handler.Resend and ResendRoute (POST /api/runs/{id}/delivery/resend, owner only, no step-up): under the delivery lease a failed delivery with fewer than 3 resends is written pending at the next round's first attempt in one write and its keyed deliver wake armed, with the same Baori-Delivery id, the ladder from its first wait and an audit log line naming who and when; 403 not owner, 409 delivery_not_failed, resend_limit_reached and resend_in_progress. Tests: TestAC20*, TestAC21*, TestAC22* in runtime/internal/delivery/resend_test.go and test/delivery-followups-go-acceptance.test.ts."
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling OWNER-RESEND, 28 November 2026) adds no resend route: after the sixth
failed attempt the run shows delivery failed, and polling GET /api/runs/<id> is the recovery.

## Fix

Add an owner-only resend for a run whose delivery failed, sending with the same Baori-Delivery id so receivers keep
deduplicating, armed through the same keyed deliver wake and ladder.
