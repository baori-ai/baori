---
id: "TD-01M6GK0WDYJ6FXPZHK9MDSF16H"
title: "npm run build fails: acme-shop runs the unwritten baori CLI, and baori and view have no tsconfig.json"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "examples/acme-shop/package.json"
  - "packages/baori/package.json"
  - "packages/view/package.json"
found_in:
  change: "01M6GJP9W351ZZT5HWV1HTWE8X"
  issue: null
  stage: "checks"
found_by: "orchestrator"
session: "13d79d78-149d-4274-8faa-afd12da189a2"
created_at: "2026-11-03T11:34:29.054Z"
reopened_at: null
issue: null
closed_reason: "The root build now builds packages/contract only, until the other workspaces have source; npm run build passes."
---

## What


