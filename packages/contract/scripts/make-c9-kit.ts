/**
 * Writes the C9 conformance kit, conformance/kit.json, that the TypeScript and Go verifiers both run. Every case is a
 * desired state signed with a test key made in memory for the run, pinned in the kit as egret-document-1 by its public
 * key alone; no private key is kept. The kit changes only through this script. Run: npm run make:c9-kit, optionally
 * with an output path.
 */
import * as crypto from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { format, resolveConfig } from 'prettier'

import { signEnvelope, type PayloadType, type SigningKey } from '../src/signing/index.js'

const kitFile = fileURLToPath(new URL('../conformance/kit.json', import.meta.url))
const outFile = process.argv[2] ?? kitFile
const previous = JSON.parse(readFileSync(kitFile, 'utf8')) as Record<string, unknown>
const desiredType = previous.payload_type as PayloadType
const snapshotType = 'application/vnd.baori.c9.permission-snapshot.v1+json' as PayloadType
const digest = 'sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08'

const base = {
  environment: 'env-prod-1',
  server: '5e'.repeat(32),
  release_digest: digest,
  sigstore_bundle_ref: {
    digest,
    media_type: 'application/vnd.dev.sigstore.bundle.v0.3+json',
  },
  target_platform: 'linux/arm64',
  trust_policy: { digest, sequence: 3 },
  trusted_root_ref: { serial: 1, expires_at: '2027-11-25T00:00:00Z', digest },
  image_digest: `sha256:${'a1'.repeat(32)}`,
  registry: 'registry.example.com/acme/agent',
  image_signature: 'MEUCIQDexampleSignature',
  image_payload: 'eyJjcml0aWNhbCI6e319',
  projection_hash: 'p-7f3a',
  config_version: 'c-12',
  policy_version: 'p-4',
  snapshot_version: 's-9',
  connector_version: '1.4.0',
  actions: ['pull', 'verify-image', 'replace', 'health', 'report'],
  issued_at: '2026-11-25T14:59:00Z',
  expires_at: '2026-11-25T15:59:00Z',
  nonce: 'FreshNonceFreshNonce0a',
  sequence: 6,
  contract_version: '1',
}

const keyOf = (keyid: string): SigningKey => ({
  keyid,
  scheme: 'ecdsa-p256-sha256',
  privateKey: crypto.generateKeyPairSync('ec', { namedCurve: 'P-256' }).privateKey,
})
const pinned = keyOf('egret-document-1')
const stranger = keyOf('egret-document-9')
const bytesOf = (document: unknown): Buffer => Buffer.from(JSON.stringify(document))

const signed = (document: unknown, key = pinned, type = desiredType): string =>
  JSON.stringify(signEnvelope(type, bytesOf(document), key))

const swapped = (envelope: string, payload: Buffer): string =>
  JSON.stringify({ ...JSON.parse(envelope), payload: payload.toString('base64') })

interface Why {
  code: string
  class: string
}
const refused = (name: string, input: string, why: Why): object => ({
  name,
  input,
  verdict: 'refuse',
  ...why,
})
const document = (name: string, change: object, why: Why): object =>
  refused(name, signed({ ...base, ...change }), why)

const changed = swapped(
  signed(base),
  Buffer.from(bytesOf(base).toString().replace('environment', 'envhronment')),
)
const jws = (previous.cases as { name: string; input_parts?: string[] }[]).find(
  (one) => one.name === 'jws',
)

const signature = (code: string): Why => ({ code, class: 'signature' })
const inDocument = (code: string): Why => ({ code, class: 'document' })
const wrongType = JSON.stringify(signEnvelope(snapshotType, Buffer.from('not json {'), pinned))

const cases = [
  { name: 'valid', input: signed(base), verdict: 'accept' },
  {
    name: 'valid-for-a-location',
    input: signed({ ...base, location: 'eu-main' }),
    verdict: 'accept',
  },
  refused('wrong-key', signed(base, stranger), signature('wrong-key')),
  refused(
    'wrong-signature',
    swapped(signed({ ...base, sequence: 7 }), bytesOf(base)),
    signature('changed-bytes'),
  ),
  refused('changed-bytes', changed, signature('changed-bytes')),
  refused('wrong-payload-type', wrongType, signature('wrong-payload-type')),
  { ...jws, verdict: 'refuse', ...signature('jws-refused') },
  document('document-shape', { extra: true }, inDocument('document-shape')),
  document('location-shape', { location: '../eu-main' }, inDocument('document-shape')),
  document(
    'off-list-action',
    { actions: ['pull', 'shell'] },
    { code: 'action-off-list', class: 'action' },
  ),
  document(
    'outside-window',
    { issued_at: '2026-11-25T13:00:00Z', expires_at: '2026-11-25T13:30:00Z' },
    inDocument('document-window'),
  ),
  document(
    'lifetime-too-long',
    { expires_at: '2026-11-25T15:59:01Z' },
    inDocument('document-window'),
  ),
  document('older-document', { sequence: 5 }, inDocument('document-older')),
  document(
    'replay',
    { nonce: 'SeenNonceSeenNonce000a' },
    { code: 'document-replay', class: 'replay' },
  ),
]

const publicKey = crypto.createPublicKey(pinned.privateKey).export({ format: 'pem', type: 'spki' })
const description = String(previous.description).replace(
  /Signed with the committed test keys of conformance\/signing\/test-keys\.json \(p256-trusted as egret-document-1\), never real keys\./u,
  'Made by scripts/make-c9-kit.ts and signed with a test key made in memory for the run (pinned as egret-document-1 by its public key alone), never real keys.',
)
const kit = {
  ...previous,
  description,
  keys: [{ keyid: pinned.keyid, scheme: pinned.scheme, public_key: publicKey }],
  cases,
}
const options = (await resolveConfig(outFile)) ?? {}
writeFileSync(
  outFile,
  await format(JSON.stringify(kit, null, 2), { ...options, filepath: outFile }),
)
