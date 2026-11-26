# @baori/signer

The laptop's signing keys and the trust policy builder, shared by the Baori CLI and the Egret console. A test release
is signed with a local test key; a strict release is signed by a presence helper that asks for the person first.

```ts
import { testKeySigner } from '@baori/signer'

const signer = await testKeySigner({ root: process.cwd(), id: 'P-01M89HTRXP29V1Q0SWGP814FR5' })
```

See [the Egret module page](../../docs/modules/egret/index/summary.md) for how the signed release travels.

## Install

```sh
npm install @baori/signer
```
