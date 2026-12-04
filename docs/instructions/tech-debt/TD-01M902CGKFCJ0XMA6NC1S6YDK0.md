---
id: "TD-01M902CGKFCJ0XMA6NC1S6YDK0"
title: "Codex and Gemini have no scrub hook, so a real case stays refused there"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Write and review a Codex and a Gemini scrub hook. Each hook runs unreviewed code at every prompt, so it needs a trust review first."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:22:58.863Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

plugins/baori

## Fix

A-08. The made-up-case scrub hook runs only for Claude Code. Where Codex or Gemini is the host there is no scrub, so a real case is refused with the made-up-case sentence.
