# @baori/momo

Momo, the learner, as a Baori module. Its one agent reads each agent's finished runs through the built-in `baori`
connection, turns surprises into lessons with their evidence and waits for a person to approve each one in the
console's approval inbox. A lesson that changes what an agent knows goes live once the checks pass; a lesson that
changes the agent leaves only as a ticket with a brief. Nothing applies itself.

```ts
import { defineConfig } from 'baori'

export const config = defineConfig({ namespace: 'com.example.shop', modules: ['@baori/momo'] })
```

Momo runs only with a licence and with its switch on for an agent. See [the learning module](../../docs/modules/learning/index/summary.md)
and [the learning loop](../../docs/design/learning-loop.md) for what it reads, what it proposes and who may approve it.

## Install

```sh
npm install @baori/momo
```
