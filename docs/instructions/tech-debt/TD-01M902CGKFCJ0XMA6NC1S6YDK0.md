---
id: "TD-01M902CGKFCJ0XMA6NC1S6YDK0"
title: "Codex and Gemini have no scrub hook, so a real case stays refused there"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Write and review a Codex and a Gemini scrub hook. Each hook runs unreviewed code at every prompt, so it needs a trust review first."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:22:58.863Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

plugins/baori

## Fix

A-08. Where Gemini is the host there is no scrub hook, so a real case is refused with the made-up-case sentence.

The Codex half (issue 196) has its code: the Baori plugin brings the hook to Codex, and a real case needs its mark. It stays open until the record of the owner's try shows a stopped message and a saved made-up case. The switch of Codex in `packages/baori/src/case/hosts.ts` is closed until then.

- A mark proves that the hook read a message of this session in the last hour. It does not prove that messages sent before the hooks were approved were scanned.
- A person can no longer save a real case from a plain terminal: it has no session.
- With no sandbox a command could forge a mark, and a command that can write in `.baori/cases/` can write a case file itself. The proof in a case is a record and no signature.
- The session id is matched with the mark and is no secret.
- Shown by the tries of 1 January 2027 on the Codex command line: a call carries the session id beside its arguments, and a command in the sandbox cannot write to `~/.baori`. With hooks that are not approved, the message reached the AI.
- Still open: that a message is stopped in Codex with the hooks approved, that the id of the call is the id of the hook, that the hook can write to `~/.baori`, and everything in Claude Code. Until this is shown, real cases are refused from both and a made-up case is asked for.
