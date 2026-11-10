# Baori

Build agents your team can understand and control.

Baori is a framework for production AI agents. You write steps and a flow in TypeScript, declare what the agent may do in `agent.yaml`, and a Go runtime (the guard) runs it: keys held, calls fenced, risky actions approved by a person, every step visible on a living view, and the evidence kept.

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI.

## Status

Design complete, first slice in progress. Nothing here is released yet.

- `docs/requirements.md`: the full requirements, the one document to read first.
- `docs/launch-scope.md`: the ten items that ship before the public launch, with what exists today.
- `packages/contract`: the contract everything meets at: JSON Schemas for the plan, `agent.yaml` and the event stream, with the refund agent as the hand-written example and tests that validate it.

## Try it

```bash
npm install
npm run build
cd examples/acme-shop
npm run dev
```

This needs Go, as it builds the guard, and no key. It prints a command that starts a refund on fakes, which pauses for an approval, and a command that answers it. See [the CLI](docs/modules/framework/features/cli/business.md). It runs on Mac and Linux only, from a clone of this repository, and `kill -9` on it leaves its guard running. See [its limits](docs/modules/framework/features/cli/business.md#limits).

## Working in this repository

```bash
npm install
npm test --workspace packages/contract
```

Node 25 or later. Go 1.26 or later for the runtime.

## Licence

MIT.
