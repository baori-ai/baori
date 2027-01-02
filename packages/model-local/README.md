# @baori/model-local

The metadata of Baori's local model driver, for a model served on this machine through the OpenAI-compatible `/v1/chat/completions`. It holds no logic: the guard makes every model call.

- The connection it needs: driver `local`, with its address read through `env('LOCAL_MODEL_URL')` as the `url` setting. The guard refuses an address that is not http or https on localhost, 127.0.0.1 or ::1. A `key` setting is optional; without it no Authorization header is sent.
- No pinned ids: the owner lists the model ids the server answers in `config/models.ts`, such as `local:llama3.1-8b`.
- A price of zero, so only the token, steps and time budgets bind its calls. A server that reports no usage counts each call's most input and output tokens.

## When a call fails

| What is wrong                        | What the guard or the command says                                                                                   |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------------------- |
| `LOCAL_MODEL_URL` is not set         | `Start a local model server, then set LOCAL_MODEL_URL to its address in .env, for example http://127.0.0.1:11434.`   |
| Nothing listens at the address       | `Nothing answers at <host>; start the server or correct the address`                                                 |
| The server does not have the model   | `<host> does not have <id>; it has: <names>. Put one of these in config/models.ts.`                                  |
| The server has no model at all       | `<host> does not have <id>; it has no models yet; add one to the server first.`                                      |
| The server gives no list it can read | `<host> does not have <id>, or LOCAL_MODEL_URL is not its plain address; check both, and leave /v1 off the address.` |

`baori doctor` and `baori dev --live` print the first. For the others the guard asks the server for `/v1/models` once, after a 404 and after no other answer, at the same address, following no redirect. It shows at most 8 names, each cut to 64 printable characters, leaves out a name that holds the connection's key, and never picks a model from the list.

## Install

Install it in your project:

```sh
npm install @baori/model-local
```

## Example

```ts
import { driver } from '@baori/model-local'

console.log(driver.url, driver.open?.maxTokens)
```

## Docs

See [Writing a model driver](../../docs/instructions/drivers/README.md) and [Models](../../docs/instructions/models/README.md).
