# @baori/model-openai

The metadata of Baori's OpenAI model driver. It holds no logic: the guard makes every model call, through Chat Completions with a forced function call.

- The connection it needs: driver `openai`, with its key read through `env('OPENAI_API_KEY')`.
- The pinned model ids it answers, a flagship and a small model, never an alias.
- A default price per million tokens for each model, in USD. `baori.prices` names the page they come from and the day they were checked.

`baori build` reads the `baori` block of this package's `package.json`, without running anything in it. The package's one module gives the same block as data.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

```ts
import { driver } from '@baori/model-openai'

const small = driver.models['gpt-5-mini-2025-08-07']
console.log(driver.version, small?.price)
```

## Docs

See [Writing a model driver](../../docs/instructions/drivers/README.md) and [Models](../../docs/instructions/models/README.md).
