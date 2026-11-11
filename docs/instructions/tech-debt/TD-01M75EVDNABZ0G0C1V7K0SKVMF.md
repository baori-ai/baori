---
id: "TD-01M75EVDNABZ0G0C1V7K0SKVMF"
title: "A live guard does not compare an MCP server's tools with the pinned hashes at start"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/guard/serve.go"
  - "runtime/internal/connector/caller.go"
found_in:
  change: "01M73DG3HB036NXEVMT0YRNKZG"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "9e15b4bd-9c21-4635-ba84-d4204c626de5"
created_at: "2026-11-11T14:05:38.826Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A live guard reads `.baori/tools.json` at start and calls an MCP tool by its pinned name. It checks the input and the answer against the pinned schemas. It does not ask the server for its tool list at start, so it does not see a description or schema the server changed after the last `baori build` that had the key set.

`baori build` with the key set is the only check of a server against its pin. `baori doctor` shows a pin no build compared as "pinned, its server not checked".

Closing it: at start in live mode, the guard lists each MCP connection's tools, hashes them as the build does, and refuses the tools whose hash differs from the tools file.
