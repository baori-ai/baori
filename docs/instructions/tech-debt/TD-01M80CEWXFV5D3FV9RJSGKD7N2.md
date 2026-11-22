---
id: "TD-01M80CEWXFV5D3FV9RJSGKD7N2"
title: "Cache usage family has no config file and no consumer"
kind: "follow-up"
severity: "low"
status: "open"
files: []
found_in:
  change: "01M804BX743JSRJZK9P7MTRT0E"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a0f290ea-41e0-4ca7-a3f9-a49f85535c2e"
created_at: "2026-11-22T01:03:20.969Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The usage families that name a connection now cover memory and knowledge (config/memory.ts and config/knowledge.ts,
checked at baori build). The cache family has no usage config file, because no cache consumer exists: nothing in the
guard or a connector reads or writes a cache through a named connection. The split was ruled in
D-01M8057V2BD0DQ0C53SZYMTGBY.

## Why it matters

A cache that wants a named connection has no place to say which one, and no build check that the name exists.

## Fix

When a consumer needs a cache, add config/cache.ts naming a connection from config/connections.ts and check it at
build the way config/memory.ts and config/knowledge.ts are checked (usage-unknown-connection first).
