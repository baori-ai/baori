---
id: "TD-01M70H54Z36AZN3H3CT0Z9SHPJ"
title: "Live egress enforcement beyond the host list, with http timeouts, retries and idempotency"
kind: "follow-up"
severity: "medium"
status: "open"
files: []
found_in:
  change: "01M70B75B8TAMCY9ZFP9G8VYVM"
  issue: "18"
  stage: "development"
found_by: "paqad-development"
session: "2d280f41-78fe-4a5e-a1b0-a1bb9b6a55da"
created_at: "2026-11-09T16:09:42.599Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

In live mode the guard refuses a tool step whose hosts are outside its connection's compiled hosts, and the connections Transport refuses any other host, a subdomain, an IP literal and a redirect target. Nothing yet sends a live request through that transport, and there is no limit on DNS answers, ports or paths, and no http timeout, retry or idempotency policy per connection.

## Why it matters

Once a live driver sends requests, the host list is the only fence.

## Fix

Route every live driver's requests through Table.Transport, resolve and pin addresses, and add per-connection timeouts, retries and idempotency.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
