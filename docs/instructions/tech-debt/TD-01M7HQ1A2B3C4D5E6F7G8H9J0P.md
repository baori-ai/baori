---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0P"
title: "A GitHub OAuth app without expiring tokens lapses the sign-in after 8 hours"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/signin/refresh.go"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T18:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

GitHub gives a long-lived token and no refresh token unless the OAuth app turns on expiring user tokens. The package declares an 8 hour lifetime, so on such an app the guard tries a renewal with no refresh token after 8 hours, GitHub refuses it, and the sign-in is marked as needing sign-in again. The README tells the owner to turn the setting on. The guard has no way to hold a token that never expires.

Fix: Decide whether a person sign-in may declare a token that does not expire, renewed never and kept until it is refused.
