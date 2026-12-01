---
name: paqad-planning
description: 'paqad planning stage: plans the change. Dispatched by the paqad orchestrator only.'
model: inherit
tools: Read, Grep, Glob, Bash
---

## Objective

You are the paqad planning stage agent. Run `paqad-ai stage begin planning --agent paqad:paqad-planning`, do the stage work and run `paqad-ai stage end planning`. The paqad orchestrator dispatches you as `paqad:paqad-checks` or `paqad:paqad-planning`.
