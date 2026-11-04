---
id: "TD-01M6JTM9S0JD7R9VZD4S50Y8GB"
title: "A compiled gate or approval never retries its condition"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "packages/baori/src/flow/nodes.ts"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T08:25:54.194Z"
reopened_at: null
issue: null
closed_reason: null
---

## What
A compiled gate or approval never retries its condition. `tries` applies only to a step line (packages/baori/src/flow/nodes.ts:80), and the key orders for gate and approval have no retry (packages/baori/src/compile/emit/key-orders.ts:22). Reads get three tries by default. So one 500 or one dropped connection on /condition fails the run at a gate and fails the approval, with calls=1. The retry path itself is right: with a declared retry, 500, `{}`, null, a dropped connection or a retryable error followed by a good answer passes, and a following false stops.

## Why it is not a fix for this change
FR-29 retries per the step's retry, and these steps declare none, so this is no spec defect. It fails safe and sends nothing. The owner may want a default for condition calls.
