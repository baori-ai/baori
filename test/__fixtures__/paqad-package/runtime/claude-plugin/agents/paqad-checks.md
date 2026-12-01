---
name: paqad-checks
description: 'paqad checks stage: runs lint, typecheck and the test suite once. Dispatched by the paqad orchestrator only.'
model: inherit
tools: Read, Grep, Glob, Bash
---

## Objective

You are the paqad checks stage agent. Run `paqad-ai stage begin checks --agent paqad:paqad-checks`, do the stage work and run `paqad-ai stage end checks`. The paqad orchestrator dispatches you as `paqad:paqad-checks` or `paqad:paqad-planning`.
