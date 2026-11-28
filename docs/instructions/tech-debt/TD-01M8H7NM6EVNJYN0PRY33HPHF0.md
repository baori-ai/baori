---
id: "TD-01M8H7NM6EVNJYN0PRY33HPHF0"
title: "No general secret scanner over the agent image build context"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/cli/build/image/image-context.ts"
found_in:
  change: "01M8H38H04P9R43F3F1S7BHCNW"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7ce4de06-d417-4eea-9dfb-aea80fc3edb4"
created_at: "2026-11-28T14:06:43.859Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling NO-SECRETS-IN-IMAGE, 28 November 2026) refuses an agent image build
when .baori/store.json or .baori/connections.json hold a field outside their names-and-endpoints schema, and keeps
.env* files out of the build context. Nothing scans the rest of the build context for secret values.

## Fix

Scan every file that enters the agent image build context for secret-shaped values (keys, tokens, private keys)
and refuse the build naming the file, never the value.
