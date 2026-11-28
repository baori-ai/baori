---
id: "TD-01M8H7NHKVNHX3548DN2NFAP8X"
title: "No owner resend of a delivery after its final failure"
kind: "follow-up"
severity: "low"
status: "open"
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
closed_reason: null
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling OWNER-RESEND, 28 November 2026) adds no resend route: after the sixth
failed attempt the run shows delivery failed, and polling GET /api/runs/<id> is the recovery.

## Fix

Add an owner-only resend for a run whose delivery failed, sending with the same Baori-Delivery id so receivers keep
deduplicating, armed through the same keyed deliver wake and ladder.
