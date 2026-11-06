# Acme Shop (the demo)

**State:** built (the refund and fraud-check agents compile to the contract example plan). `npm run dev` starts the refund from its sample in `samples.json` on fakes, through [the CLI](../../framework/features/cli/business.md). The page to watch it on is still to come. **Package:** `acme-shop` (private).

## What it will be for

A support desk for a made-up webshop that runs entirely on fakes: no key, no account, no mail server. It is where Baori shows what it does: a refund agent with parallel lookups, a fraud-check sub-agent, an approval over 100 EUR and two over 1,000 EUR, a guarded write, a skill and a notification.

## The first-slice milestone

`npm run dev` here, press play on the "140 EUR refund" sample, watch the ticket travel, approve with amount 120, and the run finishes with amount 120. The play button and the page wait for the living view; today the printed commands start the run and answer its approval. The time from the command to the first step starting is under 60 seconds.

## What the manifest already fixes

| Item | Value |
| --- | --- |
| Scripts | `dev` (`baori dev`), `build` (`baori build`), `test` (`tsx --test tests/*/*.test.ts`) |
| Depends on | `baori`, `zod` |

The root `npm run dev` runs this workspace's `dev`.

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 7: the refund and fraud-check agents. The hand-written target for the refund agent is the [refund example](../../contract/features/refund-example/business.md) in the contract.

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.
