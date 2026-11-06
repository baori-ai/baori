---
id: "TD-01M6HG2YDJ80YP6F85GFEA9QCT"
title: "packages/view lacks sideEffects: false (RL-98fd)"
kind: "debt"
severity: "low"
status: "closed"
files:
  - "packages/view/package.json"
found_in:
  change: null
  issue: null
  stage: null
found_by: "paqad-review"
session: "e495da16-f37b-42b4-9444-c1174ed0dd02"
created_at: "2026-11-03T20:02:25.324Z"
reopened_at: null
issue: null
closed_reason: "packages/view/package.json now lists its CSS files in sideEffects, so a later import of tokens.css is kept."
---

## What

rule:RL-98fd at packages/view/package.json:1: the library @baori/view does not declare "sideEffects": false. The file came into change 01M6GZDJMFCR8N3AZCWZVSY2WP only because its engines line moved to >=25; the view has no source yet. Fix: add "sideEffects": false when the view gets source.
