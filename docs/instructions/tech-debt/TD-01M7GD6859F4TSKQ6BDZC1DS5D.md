---
id: "TD-01M7GD6859F4TSKQ6BDZC1DS5D"
title: "Postgres version 6 indexes are built inside the migration transaction"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/sqlstore/runsearch/query.go"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T20:08:15.246Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

FR-34 asks that index creation not block run writes for long. CREATE INDEX CONCURRENTLY cannot run inside the migration transaction every version uses, so the version 6 indexes are built plainly. Fine while runs tables are small; large stores need a concurrent build step outside the transaction.
