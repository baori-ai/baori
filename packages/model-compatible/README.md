# @baori/model-compatible

The metadata of Baori's generic model driver: one driver for any hosted service that speaks the OpenAI chat completions format. Mistral is the first service tested and named. The package holds no logic: the guard makes every model call, through its Transport fence, as a forced function call.

- The connection it needs: driver `compatible`, a base address in `url` (the part before `/chat/completions`, such as `https://api.mistral.ai/v1`) and a key read through `env()`.
- The base address must be https and name a host off this machine; the build adds its host to the connection's hosts and the guard reaches only that host and port. A model on this machine is the local driver's, whose rule is unchanged.
- A company's own model server on a private network is reached only at the exact host and port its address names, over https.
- Mistral's pinned model ids and their prices, and `mistral-embed`. Any other model is named with its own price in `config/models.ts`; a model with no price stops the build, and zero is allowed for a server the business runs.

## Mistral as tested

The facts the driver relies on, from Mistral's API reference (https://docs.mistral.ai/api/) and pricing page (https://mistral.ai/pricing#api-pricing), recorded on 15 November 2026:

| Fact               | Mistral                                                                              | The driver                                                          |
| ------------------ | ------------------------------------------------------------------------------------ | ------------------------------------------------------------------- |
| Chat path          | `POST {base}/chat/completions`                                                       | the same path under the base address                                |
| Most output tokens | `max_tokens`; an unknown key such as `max_completion_tokens` is refused with 422     | sends `max_tokens`                                                  |
| Forcing the tool   | `tool_choice` is `auto`, `none`, `any`, `required` or a named function               | sends `any` with one tool, `answer`                                 |
| Tool call ids      | nine letters and digits, unlike OpenAI's `call_` ids                                 | never sends an id back, reads any length                            |
| Streamed usage     | the last data frame before `[DONE]` carries `usage`                                  | asks with `stream_options.include_usage` and reads that frame       |
| Errors             | 400 bad request, 401 bad key, 422 validation, 429 rate limit with `Retry-After`, 5xx | 429 and 5xx are retried after `Retry-After`; any other 4xx is final |
| Embeddings         | `POST {base}/embeddings`, model `mistral-embed`, 1024 dimensions                     | the shared embeddings call                                          |

| Model id              | Input per million | Output per million |
| --------------------- | ----------------- | ------------------ |
| `mistral-small-2506`  | 0.10 USD          | 0.30 USD           |
| `mistral-medium-2505` | 0.40 USD          | 2.00 USD           |
| `mistral-large-2411`  | 2.00 USD          | 6.00 USD           |
| `mistral-embed`       | 0.10 USD          | none               |

`baori.prices` names the page and the day. Prices change; check them against the page before a launch.

A call whose answer carries no usage counts its most possible tokens and is marked an estimate, so its cost is shown as unknown, never as zero.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

```ts
// config/connections.ts
mistral: { driver: 'compatible', url: 'https://api.mistral.ai/v1', key: env('MISTRAL_API_KEY') }

// config/models.ts
cheap: [{ model: 'compatible:mistral-small-2506', connection: 'mistral' }]
```

## Smoke test

`test/model-mistral-smoke.test.ts` makes one forced tool call to Mistral only with `MISTRAL_API_KEY` set and `BAORI_LIVE_SMOKE=1`; otherwise it skips and says what to set. It prints no value.

## Docs

See [Models](../../docs/instructions/models/README.md).
