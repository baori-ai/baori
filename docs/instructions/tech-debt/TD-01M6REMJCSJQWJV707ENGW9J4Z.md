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

`paqad-ai update` reinstalls paqad's git hooks. Once lefthook owns `.git/hooks/pre-push`, the installer does not see its check in that file and appends its block to the end. That block's exit status then replaces lefthook's, so a failed `npm run rules` or `paqad-ai git-workflow check-push` job no longer stops the push.

## Why it is not fixed here

The cause sits in paqad's installer, outside this repository. The owner chose to track it rather than work around it in this change.

## Follow-up

## What now catches it

`scripts/check-pre-push-hook.mjs` fails when `.git/hooks/pre-push` holds anything after lefthook's call, or does not run lefthook at all. It runs in the `pre-push-hook-intact` pre-commit job and in `npm test` through `test/pre-push-hook.test.ts`. The append was reproduced in a scratch repo with paqad's own `installGitHooks`: a push with a pre-push job that always fails was refused before the install and went through after it, and the check failed on that hook and stopped a commit.

## What remains, so this stays open

The stop can still be lost. The check runs at the next commit or test run, not at the push: `paqad-ai update` followed straight by `git push` goes through with a failed job, and `--no-verify` or `LEFTHOOK=0` skip the job. It reads what follows lefthook's call, so a line put before the call is not seen. The cause is upstream.

## Follow-up

After any `paqad-ai update`, run `npx lefthook install --force`, or delete the two appended lines from `.git/hooks/pre-push`, which restores the stop. Close this entry when paqad's installer is fixed: `syncWorkflowHooks` in `src/git-workflow` calls `appendBlock` when `hookRunsCheck` finds no check-push line, so it should leave a hook that lefthook owns alone, or write its block before the last command, or keep that command's exit status.
