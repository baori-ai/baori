---
id: "TD-01M8RFT9D47N3J102FCRD95GCD"
title: "Baori's own plugin hook commands leave the plugin root unquoted"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "plugins/build/hooks.mjs"
found_in:
  change: "01M8RC1GWFH90XTEVERF3DAQ7Y"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "6ba925a7-6f7d-496d-ac26-50f5af69fed0"
created_at: "2026-12-01T09:43:46.254Z"
reopened_at: null
issue: null
closed_reason: "plugins/build/hooks.mjs quotes the plugin root in Baori's own hook commands (command and commandWindows) and refuses an unsafe root, proved by tests in change 01M8TRY4SAF4KDKFS74KZ3FQS9."
---

## What

Baori's own plugin hooks (erase sweep, band) are written as `node ${CLAUDE_PLUGIN_ROOT}/hooks/erase-sweep.mjs` with the plugin root unquoted (plugins/build/hooks.mjs ownHooks, carried over from plugins/build/assemble.mjs on main). Paqad's hooks in the same hooks.json quote the root. A plugin root holding a space (a Windows or macOS user name with a space) splits the path and the hook fails.

## Fix

Quote the root in ownHooks the way Paqad's commands do (`node "${root}/<path>"`), for command and commandWindows, and pin it in the hooks test.
