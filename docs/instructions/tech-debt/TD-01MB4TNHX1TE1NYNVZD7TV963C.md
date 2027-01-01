---
id: "TD-01MB4TNHX1TE1NYNVZD7TV963C"
title: "The runtime image holds a shell"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docker/runtime/Dockerfile"
  - "docs/requirements.md"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:15:42.310Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

`docs/requirements.md` section 10 said that the image holds no shell. It holds one: the last stage of `docker/runtime/Dockerfile` starts from `public.ecr.aws/lambda/provided:al2023`, which brings a shell. The image runs as user 2000, its files are not writable for that user, and agent code runs in the sealed worker.

## Why after launch

An image without a shell needs another base that Lambda accepts, or a build that takes the shell out and still starts the bootstrap and Node. Each one needs the emulator and Lambda proofs again. A trial was declined for this change.

## What would close it

A last stage that holds no shell, a proof that a shell does not start in it, and the Lambda proofs green on it.
