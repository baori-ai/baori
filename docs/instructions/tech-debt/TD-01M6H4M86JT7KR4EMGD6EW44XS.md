---
id: "TD-01M6H4M86JT7KR4EMGD6EW44XS"
title: "Contract README and .env in .gitignore"
kind: "debt"
severity: "low"
status: "closed"
files:
  - ".gitignore"
  - "packages/baori/package.json"
  - "packages/contract/package.json"
found_in:
  change: "01M6GZDJMFCR8N3AZCWZVSY2WP"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e495da16-f37b-42b4-9444-c1174ed0dd02"
created_at: "2026-11-03T16:42:09.485Z"
reopened_at: null
issue: null
closed_reason: "packages/contract/README.md exists and the root .gitignore ignores .env."
---

## What

Pre-existing, outside the SDK change: (1) packages/contract has no README.md (RL-bd6f); (2) the root .gitignore does not ignore .env (RL-ea76); (3) closed: packages/baori/bin/baori.js, the bin packages/baori/package.json declares, now exists, added by change 01M6PK1RMJMKXPXG5DJE1J9EYT. Fix each that remains in its own small change.
