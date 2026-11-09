---
id: "TD-01M70H548W7G7P6ARKD2EFTNX0"
title: "The living view draws no connection dots"
kind: "follow-up"
severity: "low"
status: "open"
files: []
found_in:
  change: "01M70B75B8TAMCY9ZFP9G8VYVM"
  issue: "18"
  stage: "development"
found_by: "paqad-development"
session: "2d280f41-78fe-4a5e-a1b0-a1bb9b6a55da"
created_at: "2026-11-09T16:09:41.887Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

baori doctor and baori dev print a green or grey dot per connection. The living view shows none.

## Why it matters

Every piece is to be visible on the view (RL-6887); a grey connection is visible only in the terminal.

## Fix

Carry each connection's state to the view and draw a dot with its word beside each tool step's connection.
