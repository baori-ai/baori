# Writing a model driver

A new model provider is two pieces: a Go adapter in the guard, and a metadata npm package. The framework never calls a model; the guard does, and it holds the key.

## The Go adapter

A package under `runtime/internal/models/<driver>/`, standard library only, that satisfies `models.Caller`. That folder is the only place a model API host may be named (RL-8808):

```go
type Caller interface {
	Call(ctx context.Context, req Request) Answer
}
```

- It fixes its own host and API version. Nothing in config or a step can change them.
- It asks for a structured answer whose schema is `req.Schema`, and quotes `req.Quote` when it is set.
- It classifies each ending as `answered`, `invalid`, `transient` (with `RetryAfter`), `timeout` or `refused`, and gives tokens in and out and the provider's request id.
- A `Reason` is one sentence with no provider body and no key.
- Its tests send through an injected `Doer`, never the network.

`guard serve --models-live` builds one caller per model connection with the key read from the guard's environment at start.

## The metadata package

`@baori/model-<driver>` holds no logic. Its `package.json` carries a `baori` block, and its one module, typed by `index.d.ts`, gives that block as data:

```json
{
  "baori": {
    "driver": "anthropic",
    "kind": "model",
    "key": "key",
    "env": "ANTHROPIC_API_KEY",
    "host": "api.anthropic.com",
    "version": "2023-06-01",
    "models": {
      "claude-haiku-4-5-20251001": {
        "maxTokens": 1024,
        "price": { "in": 1, "out": 5, "currency": "USD" }
      }
    }
  }
}
```

The build and `baori doctor` read it from the project's dependencies without running anything, so the connection shows green or grey like any other, and `config/models.ts` can only name the ids it declares.

## Later work

Anthropic is the only driver so far. The next ones are filed: [an OpenAI driver](https://github.com/baori-ai/baori/issues/21) and [a local-model driver](https://github.com/baori-ai/baori/issues/22).
