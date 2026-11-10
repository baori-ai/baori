# @baori/model-local

The metadata of Baori's local model driver, for a model served on this machine through the OpenAI-compatible `/v1/chat/completions`. It holds no logic: the guard makes every model call.

- The connection it needs: driver `local`, with its address read through `env('LOCAL_MODEL_URL')` as the `url` setting. The guard refuses an address that is not http or https on localhost, 127.0.0.1 or ::1. A `key` setting is optional; without it no Authorization header is sent.
- No pinned ids: the owner lists the model ids the server answers in `config/models.ts`, such as `local:llama3.1-8b`.
- A price of zero, so only the token, steps and time budgets bind its calls. A server that reports no usage counts each call's most input and output tokens.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

```ts
import { driver } from '@baori/model-local'

console.log(driver.url, driver.open?.maxTokens)
```

## Docs

See [Writing a model driver](../../docs/instructions/drivers/README.md) and [Models](../../docs/instructions/models/README.md).
