---
id: "TD-01M902CFJF0X9E1HSN5N244ZFG"
title: "Mollie signed next-generation webhooks (X-Mollie-Signature) are not checked"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Verify the X-Mollie-Signature header with the signing secret before the body is used. Out of scope for change 01M8ZXX2HN9Y017R16WYKCZJ11 (the 4 December Docker test pass)."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:22:57.827Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

packages/connector-mollie

## Fix

Mollie's next-generation webhooks carry an X-Mollie-Signature header. Baori's Mollie door does not check it yet; it reads the form notice and asks Mollie for the payment instead.
