---
id: "TD-01M7ASCN1F8NNZBBJSJXGPG9BM"
title: "SharePoint folder items are counted as not read on fakes only, not confirmed live"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/answer.go"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T15:46:01.367Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A SharePoint folder item listed by the drive delta is read like a file. Graph is expected to answer `400`, `404` or `406` for it, and the guard counts any of those as not read (`connector.ErrNotGiven`). That answer has only been seen on fakes; no tenant is named, so it is not confirmed live.

## Why it matters

If Graph answers a folder another way, a SharePoint sync could fail on its first folder instead of going on, or count real files as not read.

## Fix

Once a tenant or a qualifying sandbox is named, run the SharePoint live check, confirm the folder answer and skip folder items by their `folder` facet before any read. Replace the pinning test in `runtime/internal/knowledge/connection_kinds_test.go`.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
