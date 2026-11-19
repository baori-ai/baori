---
id: "TD-01M7RS62V0HXST65C8S28V0B4V"
title: "Subject show and erase miss records digested under the previous memory key after a rotation and restart"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/guard/memory_store.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T02:11:48.161Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`runtime/cmd/guard/memory_store.go` `rotatingUnder` digests subjects under the memory key read at guard start (`memoryrules.Derive(root).Digest`). After a memory key rotation and a restart, subject digests use the new key, so records written under the old key are no longer found by subject show and erase. `BAORI_MEMORY_KEY_PREVIOUS` only opens sealed fields; it is not used for subject lookups.

## Why it matters

An erasure request after a rotation and restart can miss a person's memory records (data protection).

## Fix

On subject show and erase, also look up the digest under `BAORI_MEMORY_KEY_PREVIOUS` when it is set, or re-digest subjects as part of the section 8.3 re-seal job, and test erase across a rotation plus restart.
