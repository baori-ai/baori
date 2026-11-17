---
id: "TD-01M7N8XYF584XAMGHE1VCB792F"
title: "An authorization server in the guard"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "runtime/internal/callers/verify.go"
found_in:
  change: "01M7MPMBCM2785WXAR4ZGSHGY9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T17:30:01.033Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The guard is an OAuth protected resource only: client tokens come from the customer's own authorization server, named in the Protected Resource Metadata. A customer with no authorization server cannot use the client kind until the guard issues tokens itself.

## Rating

Filed as follow-up (feature) by the sign-in kinds group (g3a) of change 01M7MPMBCM2785WXAR4ZGSHGY9, as the owner ruled at the spec freeze: the guard is an OAuth protected resource and an OIDC relying party only for now.
