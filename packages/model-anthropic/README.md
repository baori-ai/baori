# @baori/model-anthropic

The metadata of Baori's Anthropic model driver. It holds no logic: the guard makes every model call.

- The connection it needs: driver `anthropic`, with its key read through `env('ANTHROPIC_API_KEY')`.
- The pinned model ids it answers, never a `-latest` alias.
- Each model's cache-write and cache-read price per million tokens, beside its in and out price. `baori.prices` names the page they come from and the day they were checked.
- The pinned Messages API version, `2023-06-01`. The host it calls is fixed in the guard's adapter, not here.
- A default price per million tokens for each model, in USD.

`baori build` reads the `baori` block of this package's `package.json`, without running anything in it. The package's one module gives the same block as data.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

```ts
import { driver } from '@baori/model-anthropic'

const haiku = driver.models['claude-haiku-4-5-20251001']
console.log(driver.version, haiku?.price)
```

## Docs

See [Writing a model driver](../../docs/instructions/drivers/README.md) and [Models](../../docs/instructions/models/README.md).
