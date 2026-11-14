---
id: "TD-01M75WAAN0CK93VPY07MDTYH2X"
title: "Connector event triggers"
kind: "follow-up"
severity: "medium"
status: "open"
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
closed_reason: null
---

## What

A connector package's webhook block covers verifying inbound events only. Subscribing to the far side's events (registering the webhook with the vendor) is not built.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
