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

`@baori/model-<driver>` holds no logic. Its `package.json` carries a `baori` block, and its one module, typed by `index.d.ts` with the `DriverMetadata` type from `@baori/contract`, gives that block as data:

```json
{
  "baori": {
    "driver": "anthropic",
    "kind": "model",
    "key": "key",
    "env": "ANTHROPIC_API_KEY",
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

## The three drivers

| Driver | Adapter | Metadata | Connection settings |
| --- | --- | --- | --- |
| `anthropic` | `runtime/internal/models/anthropic`, the Messages API with a forced tool call and prompt caching | `@baori/model-anthropic` | `key` from `ANTHROPIC_API_KEY` |
| `openai` | `runtime/internal/models/openai`, Chat Completions with a forced function call | `@baori/model-openai` | `key` from `OPENAI_API_KEY` |
| `local` | `runtime/internal/models/local`, the OpenAI-compatible `/v1/chat/completions` on this machine | `@baori/model-local` | `url` from `LOCAL_MODEL_URL`, and an optional `key` |

The OpenAI and local adapters share `runtime/internal/models/chat`, which names no host: each adapter gives it the one address it calls. The OpenAI host is fixed in its adapter. The local address must be http or https on localhost, 127.0.0.1 or ::1, checked when the guard starts; an address that carries a user or password is refused and shown without it, and no Authorization header is sent unless the connection names a key. The local driver pins no ids: the owner lists them in `config/models.ts`, its price is zero, and a server that reports no usage counts each call's most input and output tokens as an estimate. A metadata package may declare `open` for a driver whose ids the owner lists, `url` for an address setting, and `prices` with the page its prices come from and the day they were checked.
