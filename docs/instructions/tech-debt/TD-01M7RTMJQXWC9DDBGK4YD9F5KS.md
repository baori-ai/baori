---
id: "TD-01M7RTMJQXWC9DDBGK4YD9F5KS"
title: "Runs carry no tenant, so front desk scopes use an empty tenant in the guard wiring"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/store/frontdesk/cards.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T02:37:11.754Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M804BX743JSRJZK9P7MTRT0E (D-01M8057SVG31F9YWNNRWK96S6D, D-01M809MZE1QQCSR2WJHTJ3WZC2). A run carries its tenant (runs.tenant of schema version 14, BAORI_TENANT, default default), every desk refuses a key with an empty tenant, and the guard scopes wake claims, repeats and status cards under the run's tenant (TestOnAWSDeskItemsCarryTheRunTenant)."
---

## What

Runs carry no tenant yet, so the guard wiring scopes every front desk item (status cards, approval copies, repeat
keys, rate limits, webhook de-duplication) under an empty tenant. The front desk key holds a tenant in every scope and
its conformance suite proves one tenant never reads another's item, but nothing gives it a real tenant: on one guard
per customer this is harmless; on a shared desk (the DynamoDB desk of Phase E, or one store serving many tenants) two
tenants' items under the same name would meet. Fix: give a run its tenant and pass it to the desk in the guard wiring
before any shared desk is used.
