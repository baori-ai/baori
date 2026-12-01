---
id: "TD-01M7AJ47DABEASZHW6GK1HCNFP"
title: "A set pinned to an embedding model builds when no driver declares meaning"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/baori/src/compile/memory/resolve-knowledge.ts"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T13:39:05.234Z"
reopened_at: null
issue: null
closed_reason: "Closed by the test 'an embedding-pinned set with no meaning driver is refused at build' in packages/baori/test/knowledge-meaning-build.test.ts (AC-40): baori build refuses a knowledge set pinned to an embedding model while no installed storage driver declares meaning search, with the code embedding-meaning-undeclared and a sentence that names the set and the model and says the fix. Doctor and the build share packages/baori/src/store/knowledge-meaning.ts."
---

## What

## What

A knowledge set pinned to an embedding model builds even when no installed storage driver declares search by meaning. The guard then searches it by words only and doctor says why meaning is off, but `baori build` does not refuse it.

## Why it matters

A developer can pin a model, pay nothing and get words-only search without noticing until doctor or the sync report says so.

## Fix

In the build, after the storage drivers are resolved, refuse a set with `embedding` set when the chosen knowledge driver's metadata package does not declare meaning, with a catalog sentence that names the set and the driver; pin the refusal with a build test.
