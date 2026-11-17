---
id: "TD-01M7N8XXXC5G9ZF67DY79VWQGW"
title: "SAML sign-in for the console and the user kind"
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
created_at: "2026-11-17T17:30:00.463Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The user kind and the console sign-in take OIDC and signed JWTs only. A customer whose identity provider speaks SAML only cannot sign people in until an SAML assertion check is added; it means XML signature checking and certificate rotation to maintain.

## Rating

Filed as follow-up (feature) by the sign-in kinds group (g3a) of change 01M7MPMBCM2785WXAR4ZGSHGY9, as the owner ruled at the spec freeze: the guard is an OAuth protected resource and an OIDC relying party only for now.
