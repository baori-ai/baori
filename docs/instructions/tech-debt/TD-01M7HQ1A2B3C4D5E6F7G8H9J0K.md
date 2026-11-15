---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0K"
title: "Gmail push and Calendar watch triggers are not shipped"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/connector-google-workspace/package.json"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T16:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Gmail push comes through Cloud Pub/Sub, authenticated by a Google-signed JWT, and Calendar watch channels carry only an app-set channel token. Neither is an HMAC signature the guard's signing schemes verify, so the Google Workspace package names no webhook and an agent cannot start on new mail or a changed event. Filed by FR-16.

Fix: Add a Pub/Sub JWT scheme and a channel-token check with a renewal of the watch, as a new owner decision.
