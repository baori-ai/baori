# Acme Shop (the demo)

**State:** built (the refund and fraud-check agents compile to the contract example plan). `npm run dev` starts the refund from its sample in `samples.json` on fakes, through [the CLI](../../framework/features/cli/business.md). `baori dev` prints the link of [the living view](../../living-view/index/summary.md), the page to watch it on. **Package:** `acme-shop` (private).

## What it is for

A support desk for a made-up webshop that runs entirely on fakes: no key, no account, no mail server. The fakes in `app/fakes/` are held by the worker's fake host, outside the sealed child that runs each call, so their tools reach them asynchronously and their records last across calls. It is where Baori shows what it does: a refund agent with parallel lookups, a fraud-check sub-agent, an approval over 100 EUR and two over 1,000 EUR, a guarded write, a skill and a notification. The skill is `app/support/skills/writing-refund-replies/SKILL.md`; `baori build` puts its text before the prompt of the step that names it.

## The first-slice milestone

`npm run dev` here, press play on the "140 EUR refund" sample, watch the ticket travel, approve with amount 120, and the run finishes with amount 120. The printed commands do the same without the page. `test/living-view-acceptance.test.ts` holds the run finishing with a lowered amount within 60 seconds of the command, on warm builds, so a cold `go build` is outside its clock. The milestone claims this and not safe recovery or race-free approvals. Each Play takes the next of four samples, each a fresh order. A fifth fails at the refund, as the guard allows one refund per order, and its failure line says that removing `storage/baori.db` resets it, as the claim outlives a restart.

## What the manifest already fixes

| Item        | Value                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ----------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Scripts     | `dev` (`baori dev`), `build` (`baori build`), `test` (`tsx --test tests/*/*.test.ts`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| Connections | `config/connections.ts` defines `shop` and `payments`, and `zendesk-tickets`, the [Zendesk package](../../connectors/features/zendesk/business.md) on `acme-shop.zendesk.com`, which no agent here grants since the triage agent moved to [its own project](../../support-triage/index/summary.md) on 17 November 2026, so `baori doctor` lists it not granted; each agent's `agent.yaml` grants what its tools use, read and write apart. `baori build` writes `.env.example` and `.baori/connections.json`, and `baori dev` prints the doctor table at startup, all grey and fine on fakes |
| Models      | `config/models.ts` names the pinned Anthropic models, its connections add `anthropic`, and the AI steps' prompts sit in their module folders. `baori dev --live` runs them on real tokens with tools on fakes, unless `dev.liveTools` is set; plain `baori dev` stays on fakes. See [models](../../../instructions/models/README.md)                                                                                                                                                                                                                                                         |
| Store       | `baori dev` keeps runs in the embedded store at `storage/baori.db`, which `.gitignore` lists, so a pending approval survives a restart. See [the store](../../../instructions/store/README.md)                                                                                                                                                                                                                                                                                                                                                                                               |
| Approvers   | `config/approvers.ts` names `sara` (support lead) and `maya` (finance) with their Slack user ids, and the `slack` connection reads `SLACK_BOT_TOKEN`. The refund's large-amount approval is asked in Slack beside the console when the token is set; on fakes it stays in the console. See [approval channels](../../../instructions/approval-channels/README.md)                                                                                                                                                                                                                            |
| Depends on  | `baori`, `zod`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |

The root `npm run dev` runs this workspace's `dev`.

## Its ways in

`entries/agents.ts` routes three agents: the refund on http at `/support/refunds` and on mcp, in the `support` group with an api-key and a limit of 60 a minute; the order status on http at `/order-status`, open on localhost only; and the nightly report on a schedule, daily at 6 in Europe/Amsterdam. Each manifest declares only the kinds it is routed by, so the demo builds with no warnings. See [entries](../../../instructions/entries/README.md).

## Its loop

The nightly report goes through a list with a loop: `ListOrders` lists the five orders, `.each` runs `CheckReturned` once for each, kept by the order id with `.keyedBy('id')`, and the output counts the orders that came back, 0 on the fakes. A run that is cut off goes on with the orders left. `npx baori test --scale`, run from `agents/`, plays it from `scale/nightly-report.json` on fakes, in order and shuffled in lanes. Its checks that stop the guard in the middle of a batch (acceptance 6 and 7) may read `skipped` with five items, as the run can end before the loop keeps a checkpoint. On a slow machine the loop can keep one first and the guard is stopped: acceptance 7 then reads `pass`, and acceptance 6 still reads `skipped`, as the report sends no outside action. `test/nightly-report-scale.test.ts` holds both, and `packages/view/test/page-nightly-loop.test.ts` the loop on the page.

## Its memory and knowledge

The refund agent recalls `CustomerNotes` (`app/support/memory/`), what it knows about a returning customer for 365 days, and remembers after its reply. It searches `Policies` (`app/support/knowledge/`), read from `knowledge/policies/` and a Drive folder, and cites the passages in its reply. Its `agent.yaml` grants `customer-notes:read`, `customer-notes:write` and `policies:read`. See [memory and knowledge](../../../design/memory-and-knowledge.md).

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 7: the refund and fraud-check agents. The hand-written target for the refund agent is the [refund example](../../contract/features/refund-example/business.md) in the contract.

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.

**Phase I (27 November 2026):** the project now lives in `examples/acme-shop/agents` (AF-D165). Its workspace and tests run from there: `npm test --workspace examples/acme-shop/agents`.
