---
id: "TD-01M75WA7RBS44WP8S8SNSXDWXY"
title: "Returning a run's output on the way in"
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
created_at: "2026-11-11T18:00:55.792Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The output check closes TD-01M6TWBSBBABJ0QAFQNSQB430F. A way in still answers 202 with the run id only; returning the checked output to the caller (a synchronous answer or a callback) is not built.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
