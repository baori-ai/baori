/**
 * Writes the C10 chain kit, conformance/c10-chain/cases.json, that the TypeScript and Go chain checkers both run: each
 * case is a current trust policy, the next policy, release or approval statement in its Sigstore bundle, the clock,
 * the context and the verdict, accept or a named code. The cases are data in scripts/c10-chain-specs.json. Keys are
 * derived from fixed names, never real keys, and only their public halves are written. Run:
 * npx tsx scripts/make-policy-chain-kit.ts [output path].
 */
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { format, resolveConfig } from 'prettier'

import type { PayloadType } from '../src/signing/index.js'
import { bundleOf, bytesOf, previousOf, type KitKey } from './chain-kit-parts.js'
import { bases, keys, nextPolicy, release, statement, type Json } from './chain-kit-documents.js'

const kitFile = fileURLToPath(new URL('../conformance/c10-chain/cases.json', import.meta.url))
const outFile = process.argv[2] ?? kitFile

type Kind = 'policy' | 'break-glass' | 'release' | 'approval'
interface Spec {
  name: string
  rule: number
  kind: Kind
  base?: string
  change?: Json
  signers: string[]
  now?: string
  context?: Json
  code: string | null
}
const specs = JSON.parse(
  readFileSync(new URL('c10-chain-specs.json', import.meta.url), 'utf8'),
) as {
  now: string
  cases: Spec[]
}
const payloadTypes: Record<'policy' | 'release' | 'approval', PayloadType> = {
  policy: 'application/vnd.baori.trust-policy.v1+json',
  release: 'application/vnd.baori.release.v1+json',
  approval: 'application/vnd.baori.approval-statement.v1+json',
}

const signerOf = (name: string): KitKey => {
  const found = keys[name]
  if (found === undefined)
    throw new Error(`The case names the key ${name}, which the kit does not hold.`)
  return found
}
const baseOf = (spec: Spec): Json => bases[spec.base ?? 'current'] ?? {}
const documentOf = (spec: Spec): Json => {
  if (spec.kind === 'release') return release
  if (spec.kind === 'approval') return statement(spec.change ?? {})
  return nextPolicy(baseOf(spec), spec.change ?? {})
}

const committed = existsSync(kitFile)
  ? (JSON.parse(readFileSync(kitFile, 'utf8')) as { cases: { bundle: string }[] }).cases.map(
      (one) => one.bundle,
    )
  : []
const previous = previousOf(committed, Object.values(keys))
const cases = []
for (const spec of specs.cases) {
  const payloadType = payloadTypes[spec.kind === 'break-glass' ? 'policy' : spec.kind]
  const signed = { payloadType, bytes: bytesOf(documentOf(spec)), keys: spec.signers.map(signerOf) }
  cases.push({
    name: spec.name,
    rule: spec.rule,
    kind: spec.kind,
    now: spec.now ?? specs.now,
    current: baseOf(spec),
    ...(spec.context === undefined ? {} : { context: spec.context }),
    bundle: await bundleOf(signed, previous),
    verdict: spec.code === null ? 'accept' : 'refuse',
    ...(spec.code === null ? {} : { code: spec.code }),
  })
}
const kit = {
  description:
    'The C10 chain kit, made by scripts/make-policy-chain-kit.ts from scripts/c10-chain-specs.json: every chain checker in TypeScript or Go gives each case its verdict. A case holds the current policy, the next policy (kind policy or break-glass), release or approval statement as the exact text of its Sigstore bundle, the clock and the context. Keys are test keys derived from fixed names; only their public halves are written, inside the policies.',
  payload_types: payloadTypes,
  cases,
}
const options = (await resolveConfig(kitFile)) ?? {}
writeFileSync(
  outFile,
  await format(JSON.stringify(kit, null, 2), { ...options, filepath: kitFile }),
)
