# pilot-brain

The Brain pilot: a Baori project that loads `@baori/brain` and runs intake, watch and brief over its own tools, read
only. Its `baori.config.ts` lists the module, and `entries/brain.ts` schedules the three agents.

```ts
import { defineConfig } from 'baori'

export const config = defineConfig({ namespace: 'ai.baori.pilot', modules: ['@baori/brain'] })
```

Build it with `npm run baori:build`. See [the Brain instructions](../../docs/instructions/brain/README.md) for the
tools the agents use and the See board.

The app lives in `agents/` (AF-D165). Paths in this file are relative to it, and `npm run` and `npm test` run from `agents/`.

## Install

```sh
npm install
```
