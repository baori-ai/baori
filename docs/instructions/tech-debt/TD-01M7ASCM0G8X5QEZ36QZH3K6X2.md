---
id: "TD-01M7ASCM0G8X5QEZ36QZH3K6X2"
title: "Notion reads only a page's first hundred blocks, with no child blocks"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "packages/connector-notion/package.json"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T15:46:00.312Z"
reopened_at: null
issue: null
closed_reason: "Closed by AC-49: the Notion read pages next_cursor and reads has_children blocks within 50 calls and depth 3, a 429 counted, a cut page named; proven by test/loose-ends-connectors-go-acceptance.test.ts 'AC-49, TD-01M7ASCM0G8X5QEZ36QZH3K6X2' and the replaced pinning test in packages/connector-notion/test/package.test.js."
---

## What

## What

The Notion source reads a page with one call of its block list (`read-blocks`, `GET /v1/blocks/{block_id}/children`), with no cursor and no child blocks, so only a page's first hundred top-level blocks are read. A longer page loses its tail, and text inside a toggle or a column is not read.

## Why it matters

A help article longer than a hundred blocks, or one that keeps its answers in toggles, is searched only in part, and the sync report does not say so.

## Fix

Let the source read block page through the block list with `next_cursor` and read the children of a block whose `has_children` is true, within a bound on calls per page. Replace the pinning test in `packages/connector-notion/test/package.test.js` with one that proves the whole page is read.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
