---
id: "TD-01M7ASCNHKESVPMANSG3K6HJWX"
title: "A Drive file whose download answers application/json is refused"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/answer.go"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T15:46:01.883Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The live executor reads every answer whose Content-Type is `application/json` as the tool's JSON output and checks it against the output schema (`runtime/internal/connector/answer.go`, `answerOf`). A Drive file whose download answers `application/json` is a file's content, not the tool's output, so its read is refused.

## Why it matters

A JSON file kept in a picked Drive folder fails its read and is reported as a failed read rather than read or counted as not read.

## Fix

Let a read tool whose 2xx answers are file content (the `content` and `mediaType` fields) take a JSON answer as content, and decide by the read admitted types whether it is read. Replace the pinning test in `runtime/internal/connector/http_kinds_test.go`.
