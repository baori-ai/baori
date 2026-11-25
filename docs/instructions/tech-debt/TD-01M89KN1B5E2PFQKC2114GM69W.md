---
id: "TD-01M89KN1B5E2PFQKC2114GM69W"
title: "A deployed guard tells public visitors to run npm run build"
kind: "bug"
severity: "low"
status: "open"
files:
  - "docker/runtime/Dockerfile"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-25T15:02:12.020Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A deployed environment's front door answers `GET /` with 503 and "The view is not built yet: run npm run build at the
top of the repository, then reload this page." (25 November 2026, deployed with `baori deploy --target aws`). The
runtime image (`docker/runtime/Dockerfile`) does not carry the built living view, so the guard falls back to a message
written for a developer working in the repository, which any visitor to the public address now sees.

## Fix

Decide whether the deployed image serves the living view. If it does, build it into the image; if it does not, answer
`/` on a deployed guard with a short neutral page or 404 that tells a visitor nothing about the repository. Test the
answer on the Lambda path.
