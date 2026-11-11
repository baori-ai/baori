---
id: "TD-01M75N51V1SEXHWX8P66NCJ2NN"
title: "API description and package tools have no live HTTP executor"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/connector/caller.go"
found_in:
  change: "01M73DG3HB036NXEVMT0YRNKZG"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "9e15b4bd-9c21-4635-ba84-d4204c626de5"
created_at: "2026-11-11T15:55:45.853Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Tools of an API description and of a connector package are generated, granted, approved and played on fakes. In live mode the guard refuses them with one sentence naming the connection and the tool, before any key is read and before any network contact (FR-48, D-01M73DWW1BKPPM7K1S2FHXK9YJ). The HTTP executor that would call them live is not built yet. MCP tools do call live through the guard.
