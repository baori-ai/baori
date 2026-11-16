---
id: "TD-01M77BT3214FWK9ABX7A34PQBY"
title: "The Teams approval channel driver on the same seam"
kind: "follow-up"
severity: "medium"
status: "closed"
files: []
found_in:
  change: "01M778JVM53HGXA10T5MRD83RG"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T07:50:58.348Z"
reopened_at: null
issue: null
closed_reason: "runtime/internal/channels/teams implements channels.Driver beside Slack, reuses the card and change form the runtime composes, and passes channeltest unchanged on its fake; answers go through the one check path after the Bot Framework token and tenant are verified. Tests: test/teams-channel-acceptance.test.ts AC-36 to AC-44, TestAC36TheTeamsFakePassesTheDriverConformance."
---

## What

## What

The Teams approval channel driver is the immediate follow-up of L9. It implements channels.Driver beside the Slack one, reuses the card the runtime composes in runtime/internal/channels, and must pass the driver-agnostic assertions in runtime/internal/channels/channeltest unchanged.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
