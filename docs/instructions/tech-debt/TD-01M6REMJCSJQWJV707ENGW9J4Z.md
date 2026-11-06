---
id: "TD-01M6REMJCSJQWJV707ENGW9J4Z"
title: "paqad-ai update appends to lefthook's pre-push hook, so a failed job no longer stops the push"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "lefthook.yml"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T12:51:46.684Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`paqad-ai update` reinstalls paqad's git hooks. Once lefthook owns `.git/hooks/pre-push`, the installer does not see its check in that file and appends its block to the end. That block's exit status then replaces lefthook's, so a failed `npm run rules` or `paqad-ai git-workflow check-push` job no longer stops the push.

## Why it is not fixed here

The cause sits in paqad's installer, outside this repository. The owner chose to track it rather than work around it in this change.

## Follow-up

After any `paqad-ai update`, delete the two appended lines from `.git/hooks/pre-push`, which restores the stop. Close this entry when the installer leaves a lefthook-owned hook alone, or runs its check without replacing lefthook's exit status.
