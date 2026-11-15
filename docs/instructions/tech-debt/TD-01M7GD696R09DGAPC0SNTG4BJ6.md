---
id: "TD-01M7GD696R09DGAPC0SNTG4BJ6"
title: "Mistral prices and the tracing page's image versions need a check against the live pages"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "packages/model-compatible/package.json"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T20:08:16.316Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The Mistral model ids and prices in packages/model-compatible and the pinned Langfuse and grafana/otel-lgtm versions in docs/instructions/telemetry/README.md were written without reading the vendors' live pages during the build. Check each against its page and update the dates.
