---
id: "TD-01M8HYABXFBVT6JJZ2JV2WHCFJ"
title: "The fence refuses an honest DNS64 on 64:ff9b:1::/96 with a zero suffix"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connections/fence_embedded.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:32.192Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The fence (change 01M8HT3D7RWRDKE506V8H6E9JV, ruling OQ-T and AC-5 to AC-9) cannot know the prefix length of a `64:ff9b:1::/48` translator, so it reads the hidden IPv4 at every layout that fits (/48, /56, /64 and /96) and refuses when any reading is not public, and it refuses bits 64 to 71 set. An honest DNS64 that uses `64:ff9b:1::/96` with a zero suffix reads as 0.0.x.x at the /48 layout, inside 0.0.0.0/8, and is refused. The well-known `64:ff9b::/96` is unaffected. The choice is safe by default (RL-b6bf) and logged in docs/decisions-during-build.md and docs/instructions/connectors/live.md.

Today's behaviour is pinned by `TestAC6LocalUseNAT64HidingANonPublicIPv4AtAnyPrefixLengthIsRefusedAndAPublicOneIsReached` in `runtime/internal/connections/fence_embedded_test.go`.

## Fix

Let a project declare the translator prefix length it uses, or read it from the resolver, and then check one layout.
