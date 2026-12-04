---
id: "TD-01M902CRCXS6EZ6F58R7Y24ZEN"
title: "A trust policy that allows a GitHub ref ending in * cannot release keylessly"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Decide whether a wildcard ref should match by prefix, and if so add the rule to ciidentity and the guard together."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:23:06.868Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

runtime/internal/keyless

## Fix

The Fulcio build certificate names an exact ref, so a wildcard ref cannot be pinned. The guard fails closed. A policy with a ref ending in * (allowed by ciidentity rule 18) releases only with a key.
