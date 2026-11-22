---
id: "TD-01M70H53JG3PHFSRKF1N0XNM0T"
title: "Usage families that name a connection: storage, memory, knowledge, cache"
kind: "follow-up"
severity: "low"
status: "closed"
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
closed_reason: "Closed by change 01M804BX743JSRJZK9P7MTRT0E. Memory and knowledge now have usage config files (config/memory.ts defineMemoryHomes, config/knowledge.ts defineKnowledgeHomes), each naming a connection from config/connections.ts and checked at baori build with usage-unknown-connection, usage-no-document-home and usage-memory-home. Storage already names its connection in config/store.ts. The cache family is split into TD-01M80CEWXFV5D3FV9RJSGKD7N2 (D-01M8057V2BD0DQ0C53SZYMTGBY)."
---

## What

## What

Decision 46 names a third layer, the usage, which names a connection. Only connections and the tool's own declaration exist.

## Why it matters

Storage, memory, knowledge and cache have no place to say which connection they use.

## Fix

Add each usage family with its config file, naming a connection from config/connections.ts, checked at build like a tool's declaration.
