---
id: "TD-01M6TWBSBBABJ0QAFQNSQB430F"
title: "Output returned on the entry point that started a run"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "runtime/internal/mcp/methods.go"
found_in:
  change: "01M6TJ4X618HFMHNTRZMD6V5N6"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6230a64e-fefc-4a5c-92b1-488ed1aa0bb6"
created_at: "2026-11-07T11:30:07.824Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Later work from the entries change. A route answers 202 with the run id and MCP tools/call answers the run id; neither returns the run's output. Requirements 7.8 asks for output on the entry point (live stream, signed callback or a connector).
