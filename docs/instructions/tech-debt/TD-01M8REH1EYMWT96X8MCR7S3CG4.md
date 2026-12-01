---
id: "TD-01M8REH1EYMWT96X8MCR7S3CG4"
title: "The bundled Paqad installs its optional engines on demand from version ranges, not exact versions"
kind: "debt"
severity: "low"
status: "open"
files:
  - "plugins/baori/paqad-pin.json"
  - "plugins/build/unpack.mjs"
found_in:
  change: "01M8RC1GWFH90XTEVERF3DAQ7Y"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6ba925a7-6f7d-496d-ac26-50f5af69fed0"
created_at: "2026-12-01T09:21:14.644Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The bundled paqad-ai 1.135.0 does not ship its two optional engines, `@huggingface/transformers` and `openai`, and the Baori plugin build refuses a package or a built output that carries either (`plugins/build/unpack.mjs` `engineProblems`). Paqad installs them on demand instead: `maybeStartOptionalEngineInstall` in Paqad's `src/core/optional-package.ts` runs `runtime/scripts/install-engine.mjs` with `npm install` into the plugin's data folder (`CLAUDE_PLUGIN_DATA`, for Baori `~/.claude/plugins/data/baori-eliyce`), from the versions in Paqad's `package.json`. Paqad 1.135.0 has no `paqadEngines` field, so those versions are ranges (`^4.3.2` and `^7.62.0`), not exact versions: two Baori users on the same plugin version can get different engine versions, and the install reaches the npm registry at run time.

## Fix

Ask Paqad to publish exact engine versions (`paqadEngines` in its `package.json`, which `pinnedEngineSpecs` already reads), then check in the Baori build that both are exact. Until then the ranges are accepted (ruling of 1 December 2026, change 01M8RC1GWFH90XTEVERF3DAQ7Y).
