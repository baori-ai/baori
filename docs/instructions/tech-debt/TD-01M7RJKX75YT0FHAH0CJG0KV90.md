---
id: "TD-01M7RJKX75YT0FHAH0CJG0KV90"
title: "Parallel branches run in one process until the Lambda driver splits them into their own invocations"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "runtime/internal/engine/group.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T00:17:01.127Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

B2 rule 2 (FR-66, ruling D-01M7RGS5BD4M2S547M62KT20K7): on a server, parallel branches of a group stay in one guard process. Running each branch in its own invocation needs the Lambda driver (Phase E), which gives each invocation its own time limit and lets a branch park and resume on its own record.

Land with the Lambda driver: split a group's branches into their own invocations, each resuming from the run's record, with the split function answering split for parallel branches only where the invocation seam is present. A pin test holds today's one-process behaviour until then.
