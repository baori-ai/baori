---
id: "TD-01M902CJDTJEPEQWMS1ET48GYJ"
title: "There is no local TLS front for the connector, so a browser needs a real origin"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "Add an optional local TLS front (for example a small proxy in the compose harness) that a developer can start with one command."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:23:00.755Z"
reopened_at: null
issue: null
closed_reason: "The owner added a passkey on http://localhost:8444 and confirmed a made-up release with it on 2 January 2027, so no local https front is needed. A local TLS front is a settled non-goal."
---

## What

## What

docker/compose.peers.yaml

## Fix

P4-11. TLS is the operator's front. The compose proof stays the proof for the connector, and the browser steps of script B-56-O need a real https origin. Nothing in Baori terminates TLS locally.

**30 December 2026, ruled by the owner (ruling 6 of baori-ai/baori#193):** no local https front. The connector takes `http://localhost:8444` as its origin, and the steps are in `docs/drivers/server.md`. This entry stays open until a dated record in `docs/decisions-during-build.md` says that the owner added a passkey there and used it.

**2 January 2027, closed (change 01MBAK4H6081B7KD1MWRY3CNR5).** The record is in `docs/decisions-during-build.md`, under "The owner's try of the passkey page (2 January 2027)". A local TLS front is a settled non-goal: on a real server TLS is the operator's front.
