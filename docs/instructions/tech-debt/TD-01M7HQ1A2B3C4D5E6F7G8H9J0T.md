---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0T"
title: "The connectors page still lists live HTTP calls and per-person sign-in as not in this change"
kind: "debt"
severity: "low"
status: "open"
files:
  - "docs/instructions/connectors/README.md"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T23:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The "Not in this change" list of the connectors page still names live HTTP calls for API descriptions and connector packages, and sign-in for tools per end user (L10). Both are built: the live page and the sign-in page describe them. The L1 batch removed only the line about its own four connectors.

Fix: Drop the two lines, or rewrite the list as what is still not built (community publishing and the verified listing, L7), and check the page against the live and sign-in pages.
