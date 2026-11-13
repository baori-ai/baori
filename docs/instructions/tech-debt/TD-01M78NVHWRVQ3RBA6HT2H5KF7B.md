---
id: "TD-01M78NVHWRVQ3RBA6HT2H5KF7B"
title: "baori knowledge:sync waits for run 2; the guard reads folders in itself"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "packages/baori/src/cli/main.ts"
found_in:
  change: "01M782SV179QV8CM8S85ARHES9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "2dfde981-3b19-4b31-aa01-b9798ec96432"
created_at: "2026-11-12T20:05:46.498Z"
reopened_at: null
issue: null
closed_reason: "Run 2 adds baori knowledge:sync, which prints the sync report before any spend and applies it through the guard; packages/baori/test/cli-knowledge-sync.test.ts proves it."
---

## What

## What

Demo 2 check 1 of docs/design/memory-and-knowledge.md section 8.2 names `baori knowledge:sync`. Run 1 has no such command (decision D-01M783PV5EGK3A8N1WS9YV7FSK): in fakes mode the guard reads a set's folder source in before its first search, and `baori knowledge:sync` is refused as not a baori command. The test "tech debt: baori knowledge:sync is not a command yet" in packages/baori/test/cli-make-memory.test.ts pins that.

## Why it matters

A shop cannot read its documents in ahead of a run, or see what was read in, until the command exists. Live mode has no driver to read into yet.

## Fix

In run 2, add `baori knowledge:sync` that asks the guard to read every set's sources in and prints what it read, removed and could not structure; then turn the pinning test into the command's own test.
