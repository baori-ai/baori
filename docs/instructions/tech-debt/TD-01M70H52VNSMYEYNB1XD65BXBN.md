---
id: "TD-01M70H52VNSMYEYNB1XD65BXBN"
title: "Service drivers for connections, the Anthropic model driver first"
kind: "follow-up"
severity: "medium"
status: "open"
files: []
found_in:
  change: "01M70B75B8TAMCY9ZFP9G8VYVM"
  issue: "18"
  stage: "development"
found_by: "paqad-development"
session: "2d280f41-78fe-4a5e-a1b0-a1bb9b6a55da"
created_at: "2026-11-09T16:09:40.428Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The driver registry in packages/baori/src/connections/drivers.ts holds only http and fakes. A connection on any other driver stops the build naming @baori/<driver>, and this.connection() resolves only to fakes.

## Why it matters

No live system can be reached yet: a live worker refuses every connection with a stated sentence.

## Fix

Register real drivers by name, the Anthropic model driver next, each resolving this.connection() to a client in live mode with no tool change.
