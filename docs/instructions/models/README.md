# Models

An AI step names a model by a name such as `cheap` or `strong` in `agent.yaml`. `config/models.ts` says which pinned provider models answer each name, in fallback order. Fakes stay the default: tests, CI and plain `baori dev` spend zero tokens.

## config/models.ts

```ts
import { defineModels } from 'baori'

const haiku = {
  model: 'anthropic:claude-haiku-4-5-20251001',
  price: { in: 0.95, out: 4.6, currency: 'EUR' },
}

export const models = defineModels({
  cheap: [haiku],
  strong: [
    { model: 'anthropic:claude-sonnet-4-5-20250929', price: { in: 2.8, out: 14, currency: 'EUR' } },
    haiku,
  ],
})
```

- An entry is `driver:model-id`, alone or with `connection`, `price` (per million tokens) and `maxTokens`. The connection defaults to the driver's name; the price and most output tokens default to the driver package's.
- The connection is declared in `config/connections.ts`, as `anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') }`, and the agent grants it as `anthropic:read`.
- The build writes `.baori/models.json`. It never holds a key.

## Build errors

With `config/models.ts` present, each of these stops the build with a sentence that says the fix: a model name no entry answers, a driver no installed `@baori/model-*` package declares, a model id the driver does not declare (a `-latest` alias never is), a connection not declared with that driver, a price in a currency other than the agent's run budget currency, and a prompt file missing from the module folder. A project with no `config/models.ts` builds as before and runs on fakes only.

## Skills

An AI step can name a skill in `agent.yaml`, as `skill: refund-replies@1.0.0`. The skill is `skills/refund-replies/SKILL.md` in the agent's module folder, beside `prompts/`, in the open Agent Skills form: `name` and `description` in the head, the version under `metadata` in quotes, then the text. `baori make:skill` writes one.

The build puts the text of the skill before the step's prompt in `.baori/models.json`, so it is part of the built image and nothing is loaded while an agent runs. The guard counts it like any other prompt text, so it is in what a call reserves of the budget. Another version than the named one, or no file, stops the build and names the skill, also in a project with no `config/models.ts`. The plan holds the name and the version only.

## baori dev --live

`baori dev --live` checks that every model connection the agents grant is green, and stops before starting anything when one is grey, naming the connection and its env key. It prints each live model per name in fallback order, each run budget with its currency, and that tools stay on fakes. Only the guard receives the key; the worker and its sealed child never do. The view's badge says: live models, real tokens, tools on fakes.

## What the guard does

- Before every attempt it checks the step's agent grants the model's connection, then reserves the call's worst-case cost in the run's budget ledger.
- It calls the one host the adapter fixes, at a pinned API version, as a forced tool call whose input schema is the step's output schema, and checks the answer against that schema before it enters the run.
- A schema-invalid answer is asked again once, quoting only the schema error. A transient failure (429, 500, 502, 503, 529, a reset, a timeout) is tried again once after its retry-after, capped at 30 seconds. A refusal (400, 401, 403, 404, 413) moves to the next model. When the list is spent the step takes its fallback.
- Every attempt is a `model.attempt` event with its cost. A call cut at its time limit counts its most possible cost, marked as an estimate: one input token per byte of the prompt, input, schema and quote, plus a fixed 1024 tokens for what the forced tool call adds, and the model's full `maxTokens` of output.

## Prompt caching

The Anthropic adapter marks the system prompt and the tool definition with `cache_control`, so a step's repeat calls read them from the provider's prompt cache; nothing else is marked. A price may pin `cacheWrite` and `cacheRead` per million tokens beside `in` and `out`, and `@baori/model-anthropic` pins both for each model. Each `model.attempt` cost carries `cacheWriteTokens` and `cacheReadTokens`, each priced at its own rate; `tokensIn` counts only plain input, and `cached` is true when any cache read was billed. A cache miss after a prompt change is priced as a cache write, from the provider's own counts. The reservation prices every input token at the highest input rate, the cache-write rate, so a cache write never costs more than was reserved. A token budget counts cache-write and cache-read tokens with plain input and output, and they stay in the run and month token totals.

## Budgets

Every model call goes through one budget ledger in the guard. Before the call it reserves the call's worst case, its most input tokens and its `maxTokens` of output at the pinned price, against what every enforced envelope has left; the check and the hold are one act, so two AI steps running at the same time never both pass on the same remaining budget. A call whose worst case does not fit is refused before it is sent, even when its real answer would have fitted, so no answer is ever counted over the budget. A remainder exactly equal to the reservation passes.

After the call the reservation settles: a success at its reported cost, a provider error that billed nothing is released, and a call that timed out or broke settles at its worst case, marked as an estimate. A retry reserves again under a fresh attempt id once the attempt before it has settled.

A refused call is a stated sentence that says what is left and what the call could cost, `budget.stopped` is emitted and the run ends as failed; a fallback that spends no tokens may still run.

All four envelope fields are enforced on the live path, for the run and for the month:

- **money** and **tokens** through the reservation above.
- **steps** counts every step started inside the envelope; a retry is not another step.
- **time** runs from the start of the run and leaves out time the run waited on a person. A call under way when the time passes is cut off and settled at its worst case as an estimate.

### Parking at the budget

An agent may opt in to waiting for a person at its run or month money or token budget instead of failing:

```yaml
budget:
  run: { money: { amount: 2, currency: EUR } }
  park: { most: { money: { amount: 10, currency: EUR } }, wait: 1h }
```

With `park`, a call refused at the budget parks the run: steps already under way finish and settle, no new paid step starts, and `run.parked` names the budget reached, the spend so far, the limit and an estimate of what is left. The run waits with the reason `budget`. A person who may answer approvals on this machine answers with `POST /api/runs/{id}/budget`:

- `{"raise": 5, "by": "sara"}` raises the limit, which must be above the spend so far and at most `park.most`; `budget.raised` records who, and the old and new limit, and the run resumes the step it parked on.
- `{"finish": true, "by": "sara"}` lets only the parked step finish, with `budget.finish_allowed`, and then ends the run: it completes when that step was the last one, and otherwise stops, with `budget.stopped` naming who. The spend stays at or under `park.most` for the run and for the month, and no limit on record changes. It is refused (400) and the run stays parked when the step could cost more than is left under `park.most`. In a loop only the parked item's step runs.
- `{"stop": true, "by": "sara"}` ends the run as stopped, with `budget.stopped` naming who. When a write of the run was sent with no answer, the run parks after that event and ends as stopped once a person has settled the write.

In a loop the estimate is what each finished item cost so far, times the items left, rounded up to the cent, with the number of items it rests on. Outside a loop it is the worst case of the step that did not fit. It is the word `unknown`, never zero, when the source gives no total, no item has finished or a cost is not known.

An answer gives exactly one of raise, finish and stop. The first answer wins; a later one is told the run already moved on (409). A parked run nobody answers within `park.wait` stops on its own, and its `budget.stopped` says the budget stopped it. A budget answer never answers or changes an approval. Without `park` the run fails at its budget as before, and steps and time limits never park.

At a steps or time limit the step's fallback takes over when it has one, otherwise the run ends with a sentence naming the limit.

The month envelope counts across the agent's runs. A guard on a durable store keeps it in the run database, shared by every guard on it, with the rules of the [store](../store/README.md#month-spend-version-8). A guard on `--store memory` keeps every reservation, settlement, started step and stretch of run time in `.baori/spend.jsonl` (`guard serve --spend`), one append-only line each, keyed by agent and UTC calendar month and flushed to disk before the run goes on. The record holds amounts, tokens, ids and times only, never a key, a prompt or an answer. Each guard on the record holds a locked owner file under `.baori/spend.jsonl.owners/` while it runs, and marks its reservations with it. When the guard starts it settles at its worst case only a reservation whose guard is no longer running, so a second guard on the same record leaves the first guard's live reservations alone; a settle or release for a call already settled is ignored, so no call counts twice. It cuts a torn last line with a warning, and prunes months older than the last twelve. On the file, a call settled in the month after its reservation leaves that reservation open in the reserved month, so the old month over-counts by the call's worst case (TD-01M7PQ5XQHW23FQ0NC1N639RA7); the store's tables close it in the month it was reserved in. A live run is refused before any step, with a sentence naming the month budget, when the month is spent or the record cannot be read; an entry of an unknown format version counts as a reached budget, never as zero spend.

## Streaming

Every driver streams an AI step's answer: the Anthropic adapter reads the Messages stream and the OpenAI and local adapters read the Chat Completions stream, each with the standard library's line reader in `runtime/internal/models/stream.go` and no provider SDK. Only the text of the answer's own tool call is handed on, never a key, a header or a provider body. The guard merges the pieces about every 100 ms into `model.text` events (`step`, `attemptId`, `sequence`, `text`) and sends them live over the run's event stream only; the event log keeps only the final `model.attempt` and the step's output, so a replay plays from those. A reader that joins mid-stream gets one `model.text` with the text so far. A step whose output schema marks a field with a data class other than `public` streams nothing, and the view shows it writing with no words. A stream that breaks before its end is a timeout, settled at its most as an estimate unless the final usage frame arrived, and is retried under the usual retry rules with a fresh reservation before the step fails and its fallback runs.

## A model on this machine

The local driver calls a server on this machine, such as Ollama, at the address in `LOCAL_MODEL_URL`. When it cannot, one sentence says the next step:

| What is wrong                        | What the guard or the command says                                                                                   |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------------------- |
| `LOCAL_MODEL_URL` is not set         | `Start a local model server, then set LOCAL_MODEL_URL to its address in .env, for example http://127.0.0.1:11434.`   |
| Nothing listens at the address       | `Nothing answers at <host>; start the server or correct the address`                                                 |
| The server does not have the model   | `<host> does not have <id>; it has: <names>. Put one of these in config/models.ts.`                                  |
| The server has no model at all       | `<host> does not have <id>; it has no models yet; add one to the server first.`                                      |
| The server gives no list it can read | `<host> does not have <id>, or LOCAL_MODEL_URL is not its plain address; check both, and leave /v1 off the address.` |

`baori doctor` and `baori dev --live` print the first. For the others the guard asks the server for `/v1/models` once, after a 404 and after no other answer, at the same address, following no redirect. It shows at most 8 names, each cut to 64 printable characters, leaves out a name that holds the connection's key, and never picks a model from the list.

## The generic driver and Mistral

`@baori/model-compatible` is one driver for any hosted service that speaks the OpenAI chat completions format. Mistral is tested and supported: its chat models and `mistral-embed` are pinned with dated prices. The connection names the base address and the key:

```ts
mistral: { driver: 'compatible', url: 'https://api.mistral.ai/v1', key: env('MISTRAL_API_KEY') }
```

- The build adds the address's host to the connection's hosts. The guard refuses at start an address whose host the connection does not declare, and sends every call through the Transport fence to that one host and port: a redirect elsewhere, another port or plain http is refused before anything leaves.
- The address must be https and off this machine. A company's own server on a private network is reached only at its exact host and port. The local driver's same-machine-only rule is unchanged.
- A model the package does not pin is named with its own price; a model with no price stops the build (`model-unpriced`), and zero is allowed.
- A 429 with `Retry-After` and a 5xx are retried; any other 4xx, Mistral's 422 for an unknown parameter included, is final. Neither the key nor the provider's body reaches a sentence, an event or a log line.
- A streamed call asks for usage; an answer with none counts its most possible tokens as an estimate, so its cost is unknown, never zero.

`test/model-mistral-smoke.test.ts` makes one forced tool call to Mistral only with `MISTRAL_API_KEY` and `BAORI_LIVE_SMOKE=1`. The package's README lists the Mistral facts the driver relies on.

## Smoke test

`test/live-smoke.test.ts` spends real tokens only with `ANTHROPIC_API_KEY` set and `BAORI_LIVE_SMOKE=1`. It then runs acme-shop's refund agent end to end under `baori dev --live`: the build, the guard with `--models-live` and the refund flow up to its approval. It asserts that `model.attempt` events carry usage and cost, that the cost events total under five cents and that the run waits at the approval. Without both settings it starts nothing, spends nothing and says so in a test diagnostic; a test in the same file proves that gate. Build first with `npm run build`, then run `ANTHROPIC_API_KEY=... BAORI_LIVE_SMOKE=1 npx tsx --test test/live-smoke.test.ts`.

## Later work
