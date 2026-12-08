# @baori/signer

The laptop's signing keys and the trust policy builder, shared by the Baori CLI and the Egret console. A test release
is signed with a local test key; a strict release is signed by a presence helper that asks for the person first.

```ts
import { testKeySigner } from '@baori/signer'

const signer = await testKeySigner({ root: process.cwd(), id: 'P-01M89HTRXP29V1Q0SWGP814FR5' })
```

`addPolicyKey` and `removePolicyKey` add or remove one device key and return the next trust policy for the caller to
sign; they never sign, and the environments and people digests stay unchanged.

`addPolicyEnvironment(current, { project, environment, rules?, issuedAt, previousBytes? })` returns
`{ policy, peopleDocument }`: the next trust policy with one more environment (its rules, `test` unless you say
`strict`, and the digest of its own people document) and that people document's exact bytes. Every other environment
entry and its people digest stay byte-identical. It throws a sentence when the name is already there or when the
policy's `limits.max_environments` is already reached; a policy with no limits has no cap. It never signs.

The presence helper signs a release, a trust policy, an approval statement, an erase request or a config version.
A config version is signed only when its exact payload bytes pass `checkConfigVersion` from `@baori/contract`.

See [the Egret module page](../../docs/modules/egret/index/summary.md) for how the signed release travels.

## Install

```sh
npm install @baori/signer
```
