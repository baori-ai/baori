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

| Driver      | Adapter                                                                                          | Metadata                 | Connection settings                                 |
| ----------- | ------------------------------------------------------------------------------------------------ | ------------------------ | --------------------------------------------------- |
| `anthropic` | `runtime/internal/models/anthropic`, the Messages API with a forced tool call and prompt caching | `@baori/model-anthropic` | `key` from `ANTHROPIC_API_KEY`                      |
| `openai`    | `runtime/internal/models/openai`, Chat Completions with a forced function call                   | `@baori/model-openai`    | `key` from `OPENAI_API_KEY`                         |
| `local`     | `runtime/internal/models/local`, the OpenAI-compatible `/v1/chat/completions` on this machine    | `@baori/model-local`     | `url` from `LOCAL_MODEL_URL`, and an optional `key` |

The OpenAI and local adapters share `runtime/internal/models/chat`, which names no host: each adapter gives it the one address it calls. The OpenAI host is fixed in its adapter. The local address must be http or https on localhost, 127.0.0.1 or ::1, checked when the guard starts; an address that carries a user or password is refused and shown without it, and no Authorization header is sent unless the connection names a key. The local driver pins no ids: the owner lists them in `config/models.ts`, its price is zero, and a server that reports no usage counts each call's most input and output tokens as an estimate. A metadata package may declare `open` for a driver whose ids the owner lists, `url` for an address setting, and `prices` with the page its prices come from and the day they were checked.

The local adapter has words of its own for what goes wrong on a person's own machine, given to `chat` as its `Words`:

| What is wrong                        | What the guard or the command says                                                                                   |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------------------- |
| `LOCAL_MODEL_URL` is not set         | `Start a local model server, then set LOCAL_MODEL_URL to its address in .env, for example http://127.0.0.1:11434.`   |
| Nothing listens at the address       | `Nothing answers at <host>; start the server or correct the address`                                                 |
| The server does not have the model   | `<host> does not have <id>; it has: <names>. Put one of these in config/models.ts.`                                  |
| The server has no model at all       | `<host> does not have <id>; it has no models yet; add one to the server first.`                                      |
| The server gives no list it can read | `<host> does not have <id>, or LOCAL_MODEL_URL is not its plain address; check both, and leave /v1 off the address.` |

`baori doctor` and `baori dev --live` print the first. For the others the guard asks the server for `/v1/models` once, after a 404 and after no other answer, at the same address, following no redirect. It shows at most 8 names, each cut to 64 printable characters, leaves out a name that holds the connection's key, and never picks a model from the list.

# Writing a memory or knowledge driver

A memory driver and a knowledge driver are simple storage. Every rule lives in the guard: it merges, counts, appends, caps, labels trust, seals personal fields, stamps the tenant, cuts documents, ranks and fills the budget. A driver only keeps what it is given and answers the calls of its wire. The source is `docs/design/memory-and-knowledge.md`, sections 2, 5 and 6.

## The two wires

| Wire           | Calls                                                                                                                                             | Go types                          |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| `memory: 1`    | `get`, `putIfVersion`, `delete`, `deleteSubject`, `listSubject`, `scanExpired`, `count`                                                           | `runtime/internal/memory/wire`    |
| `knowledge: 1` | `storeDocument`, `deleteDocument`, `deleteSubject`, `searchWords`, `searchMeaning` (only for a driver that declares it), `listDocuments`, `count` | `runtime/internal/knowledge/wire` |

Both are versioned in `@baori/contract` and checked by a conformance suite that tests the wire: `runtime/internal/memory/conformance` and `runtime/internal/knowledge/conformance`. A driver is done when its suite passes against it.

- The tenant is in every key and every call, stamped by the guard. A driver never invents one and never mixes two.
- A memory driver keeps a record's version and refuses a put whose version is stale. Personal fields arrive sealed; a driver never sees them in clear.
- A knowledge driver stores whole passages with their address, source, data class and version, and replaces every passage of a document when a new version is stored. It never marks a passage trusted: the guard marks everything it returns untrusted.
- Neither driver is given the memory key or a subject id in clear: a subject reaches it as its digest.

## The fakes

`runtime/internal/memory/fake` and `runtime/internal/knowledge/fake` keep everything in the guard's own process and pass both suites. Fakes mode uses them, and a test, fake or replay run never writes a real store: the living view shows "would remember". The fake knowledge driver searches by words; it declares no embedding model.

## Configuring one

Run 1 builds only the fakes. A real driver (the Postgres drivers of run 2, a remote service that speaks the seven calls, or one built into the guard) is configured per installation, and the guard's key for personal fields is `BAORI_MEMORY_KEY`, read by the guard alone. In live mode the key is required: a plan whose memory keeps personal fields is refused at load while `BAORI_MEMORY_KEY` is unset, with a sentence that names the key and how to set it.

Each memory keeps records for its `keepDays`, which `baori.config.ts` can override per environment as `memory: { '<grant name>': { keepDays } }`. The guard's expiry sweep removes records past their date once a second (under `--wakes eventbridge` the sweep runs no loop in the process; it runs once a day from an outside wake), and a recall treats a record past its date as absent.
