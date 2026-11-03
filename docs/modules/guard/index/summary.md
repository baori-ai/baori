# The guard (runtime)

**State:** skeleton. **Go module:** `github.com/baori-ai/baori/runtime` (`runtime/`), Go 1.26, no dependencies.

## What it is for

The program that runs an agent's compiled plan, which developers install and never write. It holds every key, makes every model call and is the only way an agent reaches anything outside. It runs the order of steps, parallel groups, gates, approvals, waits, retries and budgets. It never runs user code itself: mappings, conditions and tool bodies go to the TypeScript worker. The promise is "we limit what a hijacked agent can do".

## What exists today

| Feature | Docs |
| --- | --- |
| The guard command | [business](../features/guard-command/business.md), [technical](../features/guard-command/technical.md) |

`runtime/internal/` is an empty package, reserved for what comes next.

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 4: standard library only, a memory store behind one store interface, an executor per step kind, HTTP and SSE out, run against a stub worker over local HTTP (`/map`, `/execute`, `/condition`, `/output`, `/fake`).

## Rules that govern it

- Standard library only until the DBOS compatibility spike adds the first dependency on purpose (RL-cc7d).
- The guard holds every key; the worker never holds a private key or provider credential (`docs/instructions/rules/baori/security-by-default.md`).

## Commands

```bash
cd runtime && go run ./cmd/guard version
```

```bash
cd runtime && go test ./...
```

## Known gap

`npm run runtime:build` points at `./cmd/baori-runtime`, which does not exist (tech debt item 2).
