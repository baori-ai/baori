---
id: "TD-01M70H53JG3PHFSRKF1N0XNM0T"
title: "Usage families that name a connection: storage, memory, knowledge, cache"
kind: "follow-up"
severity: "low"
status: "open"
files: []
found_in:
  change: "01M70B75B8TAMCY9ZFP9G8VYVM"
  issue: "18"
  stage: "development"
found_by: "paqad-development"
session: "2d280f41-78fe-4a5e-a1b0-a1bb9b6a55da"
created_at: "2026-11-09T16:09:41.169Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Decision 46 names a third layer, the usage, which names a connection. Only connections and the tool's own declaration exist.

## Why it matters

Storage, memory, knowledge and cache have no place to say which connection they use.

## Fix

Add each usage family with its config file, naming a connection from config/connections.ts, checked at build like a tool's declaration.
