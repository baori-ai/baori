---
id: "TD-01M7N8XZJH220EAZKD7GYQBFWD"
title: "Opaque access tokens checked by introspection"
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
created_at: "2026-11-17T17:30:02.164Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The client kind checks JWT access tokens only. An authorization server that issues opaque tokens needs RFC 7662 token introspection, which the guard does not call, so such tokens are refused.

## Rating

Filed as follow-up (feature) by the sign-in kinds group (g3a) of change 01M7MPMBCM2785WXAR4ZGSHGY9, as the owner ruled at the spec freeze: the guard is an OAuth protected resource and an OIDC relying party only for now.
