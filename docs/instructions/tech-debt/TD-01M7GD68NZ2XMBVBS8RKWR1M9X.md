---
id: "TD-01M7GD68NZ2XMBVBS8RKWR1M9X"
title: "Search does not mark older runs as still being filled"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/sqlstore/runs.go"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T20:08:15.780Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

AC-27 asks search to mark older runs as still being filled until the background fill ends. The fill runs and resumes, but a search page carries no such marker yet.
