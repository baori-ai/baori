---
id: "TD-01M80CEYERA7100SZK1R6HK5B4"
title: "Home updates on S3 and Drive are checked by the guard, not by If-Match"
kind: "debt"
severity: "low"
status: "open"
files: []
found_in:
  change: "01M804BX743JSRJZK9P7MTRT0E"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a0f290ea-41e0-4ca7-a3f9-a49f85535c2e"
created_at: "2026-11-22T01:03:22.548Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The guard cannot send If-Match or If-None-Match headers through a connector call, so an update of a document on a
knowledge home (S3, Google Drive) is checked by the guard against the version it read (S3 ETag, Drive file version),
not by the far side. A change made between the guard's read and its write is still caught as a named conflict by the
guard, but a second writer that does not go through the guard is not stopped by the far side's own check.

## Why it matters

The guard's check and the write are two calls, so a gap remains between them.

## Fix

Let a connector tool declare a conditional header and let the guard send it, then use it for the home update.
