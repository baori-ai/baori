---
id: "TD-01M7GQ4JRX3D9F6H0K2M5P8S1V"
title: "The build's MCP pin call does not cross the fence"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/cmd/guard/mcpcmd/mcpcmd.go"
  - "runtime/internal/connector/client.go"
found_in:
  change: "01M7D0XX05ZQK2KE6068BS0NDH"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T18:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`guard mcp`, which `baori build` runs to pin an MCP server's tool list, builds its source with `Pinning: true`, so its calls use the plain transport and may reach loopback; the acceptance MCP server runs there. Live runs never take this path: `guard serve` builds its sources without it. Pinned by TestMcpListPrintsTheToolListAndTheVersion in runtime/cmd/guard/mcp_test.go, which pins a loopback server.

Fix: give the acceptance MCP server a fence opened for tests and drop `Pinning`.
