---
id: "TD-01M75WAAN0CK93VPY07MDTYH2X"
title: "Connector event triggers"
kind: "follow-up"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M75RJ5T9SBM8QM2XC7J82AEV"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "d664bbb0-4aab-42a3-8385-e891e464d907"
created_at: "2026-11-11T18:00:58.757Z"
reopened_at: null
issue: null
closed_reason: "Connector packages declare their events and shapes (HubSpot, Zendesk, GitHub, Stripe) and a route subscribes with .on, one run per event; proven by TestAC45AC57ThreeEventsStartARunEachPerSubscribedRouteAndThePlainRouteKeepsItsEvents in runtime/internal/server/door_events_test.go and the AC-55 tests in packages/connector-*/test/events.test.js. Registration with the vendor stays manual by ruling D-01M7G91M9XVY5PDXRTRZ0XJKZQ, filed as TD-01M7GM4D6T41KXPF1BPPAGWH0D."
---

## What

A connector package's webhook block covers verifying inbound events only. Subscribing to the far side's events (registering the webhook with the vendor) is not built.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
