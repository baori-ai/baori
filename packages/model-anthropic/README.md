# @baori/model-anthropic

The metadata of Baori's Anthropic model driver. It holds no code: the guard makes every model call.

- The connection it needs: driver `anthropic`, with its key read through `env('ANTHROPIC_API_KEY')`.
- The pinned model ids it answers, never a `-latest` alias.
- The pinned Messages API version, `2023-06-01`, and the one host, `api.anthropic.com`.
- A default price per million tokens for each model, in USD.

`baori build` reads the `baori` block of this package's `package.json`, without running anything in it. See `docs/instructions/drivers/README.md`.
