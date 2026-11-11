---
id: "TD-01M75N55C4ZXMNY80EYXS3C2S3"
title: "MCP servers over stdio are not supported"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/caller.go"
found_in:
  change: "01M73DG3HB036NXEVMT0YRNKZG"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "9e15b4bd-9c21-4635-ba84-d4204c626de5"
created_at: "2026-11-11T15:55:49.418Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The MCP client speaks Streamable HTTP only. An MCP server started as a local program (stdio) cannot be a connection. The specification lists MCP servers started as a local program (stdio) among its non-goals, and its MCP client requirement (FR-4) says the client has no stdio transport.
