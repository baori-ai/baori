---
id: "TD-01M6TWBPZVVWACE7A3FR5DWQ1W"
title: "The user and client (OAuth) auth kinds"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/door/decide.go"
found_in:
  change: "01M6TJ4X618HFMHNTRZMD6V5N6"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6230a64e-fefc-4a5c-92b1-488ed1aa0bb6"
created_at: "2026-11-07T11:30:05.407Z"
reopened_at: null
issue: null
closed_reason: "The user and client auth kinds ship: TestTD01M6TWBPZVAc19UserTokenWrongSignatureAudienceExpiryRefusedAtTheEntry (AC-19) and TestTD01M6TWBPZVAc23InputFieldCannotNameActor (AC-23) in runtime/internal/server/signin_kinds_test.go perform the failures and show them refused, with AC-20 to AC-28 proven beside them."
---

## What

## What

Later work from the entries change. Only api-key and none (localhost, public) exist. user (the application's own login or SSO) and client (an MCP client over OAuth, carrying its user) are needed before an approval answered with a key can record a verified person; until then operator is a key permission, not an identity.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
