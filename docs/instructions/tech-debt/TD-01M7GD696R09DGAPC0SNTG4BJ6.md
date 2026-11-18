---
id: "TD-01M7GD696R09DGAPC0SNTG4BJ6"
title: "Mistral prices and the tracing page's image versions need a check against the live pages"
kind: "follow-up"
severity: "medium"
status: "closed"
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
closed_reason: "Closed by AC-53 (manual): Mistral ids and prices checked on docs.mistral.ai model pages and the Langfuse v4.82.0 and grafana/otel-lgtm 0.41.0 releases on their GitHub release pages on 17 November 2026; all pages were read; recorded in packages/model-compatible/README.md and docs/instructions/telemetry/README.md, with packages/baori/test/models-compatible.test.ts updated."
---

## What

The Mistral model ids and prices in packages/model-compatible and the pinned Langfuse and grafana/otel-lgtm versions in docs/instructions/telemetry/README.md were written without reading the vendors' live pages during the build. Check each against its page and update the dates.
