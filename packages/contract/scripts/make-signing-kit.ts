/**
 * Writes the shared signing kit, conformance/signing/index.json, that the TypeScript and Go verifiers both run, from
 * the hand-written case list conformance/signing/cases.json. Keys come from the committed test keys in
 * conformance/signing/test-keys.json (test only, never real keys); a missing one is made once. Keyless cases use the
 * recorded public bundle in keyless/ and roots built from the shipped trust root. The locks section builds the
 * two-lock, signed-request and enrolment vectors. Run: npx tsx scripts/make-signing-kit.ts, or with --locks to write
 * only the lock vectors and test-keys.json.
 */
import * as crypto from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { format, resolveConfig } from 'prettier'

import { pae, signEnvelope, type PayloadType, type SignatureScheme } from '../src/signing/index.js'
import { lockKits, type LocksSource } from './lock-kits.js'
import { makeKey, pemFor, type KeySpec } from './signing-kit-keys.js'

const kitDir = fileURLToPath(new URL('../conformance/signing/', import.meta.url))
const shipped = fileURLToPath(new URL('../trust/sigstore-trusted-root.json', import.meta.url))
const read = (path: string): unknown => JSON.parse(readFileSync(path, 'utf8'))
const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`
const pending: [path: string, text: string][] = []
const put = (path: string, text: string): number => pending.push([path, text])

interface Make {
  sign?: string
  scheme?: SignatureScheme
  encoding?: 'p1363'
  type?: PayloadType
  payload?: string
  flip_payload_byte?: boolean
  flip_bundle_byte?: string
  root?: { serial: number; expires_at: string }
}
interface CaseSource {
  name: string
  kind: 'envelope' | 'keyless' | 'refresh'
  payload_type: PayloadType
  make?: Make
  [field: string]: unknown
}
interface RootSpec {
  serial: number
  expires_at: string
  signers: string[]
}
interface Cases {
  description: string
  keys: Record<string, KeySpec>
  roots: Record<string, RootSpec>
  cases: CaseSource[]
  locks: LocksSource
}

const source = read(`${kitDir}cases.json`) as Cases
const keysFile = `${kitDir}test-keys.json`

const derOf = (key: crypto.KeyObject): string =>
  key.export({ format: 'der', type: 'pkcs8' }).toString('base64')

const loadKeys = (): Map<string, crypto.KeyObject> => {
  const stored = existsSync(keysFile)
    ? (read(keysFile) as { pkcs8: Record<string, string> }).pkcs8
    : {}
  const keys = new Map<string, crypto.KeyObject>()
  for (const [name, der] of Object.entries(stored)) {
    keys.set(
      name,
      crypto.createPrivateKey({ key: Buffer.from(der, 'base64'), format: 'der', type: 'pkcs8' }),
    )
  }
  for (const [name, spec] of Object.entries(source.keys)) {
    if (!keys.has(name)) keys.set(name, makeKey(spec))
  }
  return keys
}

const keys = loadKeys()
const conformanceDir = fileURLToPath(new URL('../conformance/', import.meta.url))
for (const [path, kit] of Object.entries(lockKits(source.locks, keys))) {
  put(`${conformanceDir}${path}`, json(kit))
}
const pkcs8 = Object.fromEntries([...keys].map(([name, key]) => [name, derOf(key)]))
put(keysFile, json({ description: 'Kit test keys, base64 PKCS8 DER; never real.', pkcs8 }))
const privateOf = (name: string): crypto.KeyObject => {
  const key = keys.get(name)
  if (key === undefined) throw new Error(`Add the test key ${name} to cases.json.`)
  return key
}
const schemeOf = (name: string): SignatureScheme => source.keys[name]?.scheme ?? 'ecdsa-p256-sha256'
const entryOf = (name: string): Record<string, string> => ({
  keyid: name,
  scheme: schemeOf(name),
  public_key: pemFor(privateOf(name), source.keys[name]),
})
const sigstore = (read(shipped) as { sigstore_trusted_root: unknown }).sigstore_trusted_root

const rootFile = (root: RootSpec): string =>
  json({ ...root, signers: root.signers.map(entryOf), sigstore_trusted_root: sigstore })

const envelopeOf = (type: PayloadType, payload: Uint8Array, how: Make): string => {
  const signer = how.sign ?? ''
  const key = {
    keyid: signer,
    scheme: how.scheme ?? schemeOf(signer),
    privateKey: privateOf(signer),
  }
  const envelope = signEnvelope(type, payload, key)
  if (how.encoding !== 'p1363') return JSON.stringify(envelope)
  const der = { key: key.privateKey, dsaEncoding: 'ieee-p1363' as const }
  const sig = crypto.sign('sha256', pae(type, payload), der).toString('base64')
  return JSON.stringify({ ...envelope, signatures: [{ keyid: signer, sig }] })
}

const flipBase64 = (value: string): string => {
  const bytes = Buffer.from(value, 'base64')
  bytes[2] = (bytes[2] ?? 0) ^ 1
  return bytes.toString('base64')
}

const flipPayload = (text: string): string => {
  const envelope = JSON.parse(text) as { payload: string }
  return JSON.stringify({ ...envelope, payload: flipBase64(envelope.payload) })
}

const flipBundle = (file: string, name: string): string => {
  const bundle = read(`${kitDir}${file}`) as { dsseEnvelope: { payload: string } }
  bundle.dsseEnvelope.payload = flipBase64(bundle.dsseEnvelope.payload)
  put(`${kitDir}keyless/${name}.sigstore.json`, json(bundle).replace(/\u2014/gu, '\\u2014'))
  return `keyless/${name}.sigstore.json`
}

const refreshOf = (one: CaseSource, how: Make): string => {
  const root = { serial: how.root?.serial ?? 1, expires_at: how.root?.expires_at ?? '' }
  const offered = rootFile({ ...root, signers: ['root-signer'] })
  const payload = {
    contract_version: '1',
    issued_at: '2026-11-25T11:30:00Z',
    expires_at: '2026-11-25T12:30:00Z',
    nonce: Buffer.from(one.name.padEnd(16, '.')).toString('base64url').slice(0, 22),
    sequence: root.serial,
    trusted_root: Buffer.from(offered).toString('base64'),
  }
  const file = `refresh/${one.name}.json`
  put(`${kitDir}${file}`, envelopeOf(one.payload_type, Buffer.from(JSON.stringify(payload)), how))
  return file
}

const built = (one: CaseSource): Record<string, unknown> => {
  const { make: how, ...rest } = one
  if (how === undefined) return rest
  if (how.flip_bundle_byte !== undefined)
    return { ...rest, file: flipBundle(how.flip_bundle_byte, one.name) }
  if (one.kind === 'refresh') return { ...rest, file: refreshOf(one, how) }
  const payload = Buffer.from(how.payload ?? JSON.stringify({ case: one.name }))
  const text = envelopeOf(how.type ?? one.payload_type, payload, how)
  return { ...rest, input: how.flip_payload_byte === true ? flipPayload(text) : text }
}

for (const [name, root] of process.argv.includes('--locks') ? [] : Object.entries(source.roots)) {
  put(`${kitDir}roots/${name}.json`, rootFile(root))
}
const kitKeys = Object.fromEntries(Object.keys(source.keys).map((name) => [name, entryOf(name)]))
const kit = () => ({
  description: source.description,
  keys: kitKeys,
  cases: source.cases.map(built),
})
if (!process.argv.includes('--locks')) put(`${kitDir}index.json`, json(kit()))
for (const [path, text] of pending) {
  const options = (await resolveConfig(path)) ?? {}
  writeFileSync(path, await format(text, { ...options, filepath: path }))
}
