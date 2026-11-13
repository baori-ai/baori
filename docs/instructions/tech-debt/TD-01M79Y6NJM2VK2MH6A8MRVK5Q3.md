---
id: 'TD-01M79Y6NJM2VK2MH6A8MRVK5Q3'
title: 'Schedule times missed while the guard was stopped are not reported'
kind: 'gap'
severity: 'low'
status: 'open'
files:
  - 'runtime/internal/scheduler/scheduler.go'
found_in:
  change: '01M79SPBWF7HQBXNH7SZVRHYNT'
  issue: null
  stage: 'development'
found_by: 'paqad-development'
session: 'd6affb52-d3fe-4a78-914a-8a4aa29a0690'
created_at: '2026-11-13T08:30:00.000Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

The store keeps no schedule state, so a scheduled time that passed while the guard was stopped is neither run nor shown as missed.

## Why it matters

A person reading the run list cannot see that a scheduled run never happened during a stop.
