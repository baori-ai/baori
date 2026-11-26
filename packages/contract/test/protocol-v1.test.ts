import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import { payloadTypes } from '../src/signing/types.js'
import { loadSchema, newAjv } from '../src/validate.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json
const names = readdirSync(new URL('../schema/protocol/', import.meta.url))
  .filter((file) => file.endsWith('.json'))
  .map((file) => file.replace(/\.json$/u, ''))
  .sort()
const schemas = Object.fromEntries(names.map((name) => [name, loadSchema(`protocol/${name}.json`)]))
const ajv = newAjv()
ajv.addSchema(loadSchema('common.json'))
for (const schema of Object.values(schemas)) ajv.addSchema(schema)
const check = (name: string, value: unknown): boolean => {
  const validate = ajv.getSchema(`https://baori.ai/schema/protocol/${name}.json`)
  assert.ok(validate !== undefined, name)
  return validate(value) as boolean
}
const without = (value: Json, field: string): Json => {
  const copy = { ...value }
  // eslint-disable-next-line @typescript-eslint/no-dynamic-delete -- the test removes one named field
  delete copy[field]
  return copy
}
const FRESHNESS = ['issued_at', 'expires_at', 'nonce', 'sequence']
const LIFETIME_MS: Record<string, number> = { 'identity-statement': 300_000, confirmation: 300_000 }

/** Every property name anywhere in a schema, so a retired claim nested in a definition is found too. */
const propertyNames = (node: unknown): string[] => {
  if (typeof node !== 'object' || node === null) return []
  const own = Object.keys((node as { properties?: Json }).properties ?? {})
  return [...own, ...Object.values(node).flatMap(propertyNames)]
}

// @obligation AC-53
void test('I4-c AC-53: protocol v1: one payload type per signed document, freshness inside, no iat, exp or nbf', () => {
  assert.deepEqual(names, [
    'calls-list',
    'confirmation',
    'desired-state',
    'identity-statement',
    'key-rotation',
    'observed-state',
    'permission-snapshot',
    'sync-call',
    'sync-reply',
    'trusted-root',
  ])
  for (const name of names) {
    const schema = schemas[name] ?? {}
    assert.equal(
      schema['x-baori-contract-version'],
      name === 'desired-state' || name === 'observed-state'
        ? '1.2.0'
        : name === 'sync-reply'
          ? '1.1.0'
          : '1.0.0',
      name,
    )
    assert.equal(schema.additionalProperties, false, name)
    for (const retired of ['iat', 'exp', 'nbf']) {
      assert.equal(propertyNames(schema).includes(retired), false, `${name} still names ${retired}`)
    }
    const named = payloadTypes.filter((type) => String(schema.description).includes(type))
    const required = schema.required as string[]
    if (name === 'sync-reply') {
      assert.deepEqual(named, [], 'the sync reply is not signed itself')
      continue
    }
    assert.deepEqual(named, [`application/vnd.baori.c9.${name}.v1+json`], name)
    for (const field of FRESHNESS) assert.ok(required.includes(field), `${name} requires ${field}`)
  }
})

// @obligation AC-53
void test('I4-c AC-53: every protocol sample validates and keeps its lifetime, and an extra field is refused', () => {
  for (const name of names) {
    const sample = read(`conformance/samples/${name}.json`)
    assert.equal(check(name, sample), true, `${name}: ${JSON.stringify(ajv.errors)}`)
    assert.equal(check(name, { ...sample, extra: 1 }), false, name)
    if (name === 'sync-reply') continue
    assert.equal(check(name, { ...sample, iat: 1 }), false, `${name} refuses iat`)
    const life = Date.parse(String(sample.expires_at)) - Date.parse(String(sample.issued_at))
    assert.ok(life > 0 && life <= (LIFETIME_MS[name] ?? 3_600_000), name)
    const { nonce, ...noNonce } = sample
    assert.equal(typeof nonce, 'string')
    assert.equal(check(name, noNonce), false, `${name} requires a nonce`)
    assert.equal(check(name, { ...sample, sequence: 0 }), false, `${name} sequence starts at 1`)
  }
  const reply = read('conformance/samples/sync-reply.json')
  const jws = 'header.payload.signature'
  assert.equal(check('sync-reply', { ...reply, desired: jws }), false, 'a JWS is not an envelope')
})

// @obligation AC-53
void test('I4-c AC-53: key-rotation and trusted-root exist, and the shipped root is a root file', () => {
  const shipped = readFileSync(new URL('../trust/sigstore-trusted-root.json', import.meta.url))
  const rootFile = ajv.getSchema(
    'https://baori.ai/schema/protocol/trusted-root.json#/$defs/rootFile',
  )
  assert.ok(rootFile !== undefined)
  assert.equal(rootFile(JSON.parse(shipped.toString())), true, JSON.stringify(rootFile.errors))
  assert.equal(
    rootFile({ serial: 0, expires_at: 'x', signers: [], sigstore_trusted_root: {} }),
    false,
  )
  const offered = read('conformance/samples/trusted-root.json')
  assert.deepEqual(Buffer.from(String(offered.trusted_root), 'base64'), shipped)
  const rotation = read('conformance/samples/key-rotation.json')
  assert.equal(
    check('key-rotation', { ...rotation, keys: [] }),
    false,
    'a rotation names at least one key',
  )
  const noScheme = (rotation.keys as Json[]).map((key) => without(key, 'scheme'))
  assert.equal(
    check('key-rotation', { ...rotation, keys: noScheme }),
    false,
    'every key declares its scheme',
  )
})

// @obligation AC-18
void test('I4-c AC-18: desired state v1 fields', () => {
  const valid = read('conformance/samples/desired-state.json')
  assert.equal(check('desired-state', valid), true)
  const required = [
    'release_digest',
    'sigstore_bundle_ref',
    'target_platform',
    'trust_policy',
    'trusted_root_ref',
  ]
  for (const field of required) {
    assert.equal(
      check('desired-state', without(valid, field)),
      false,
      `desired state without ${field}`,
    )
  }
  const policy = valid.trust_policy as Json
  const noDigest = without(policy, 'digest')
  assert.equal(
    check('desired-state', { ...valid, trust_policy: noDigest }),
    false,
    'the trust policy carries its digest',
  )
  const bundle = { ...(valid.sigstore_bundle_ref as Json), digest: 'sha256:short' }
  assert.equal(
    check('desired-state', { ...valid, sigstore_bundle_ref: bundle }),
    false,
    'the bundle is content-addressed',
  )
  assert.equal(check('desired-state', { ...valid, target_platform: 'Linux AMD64' }), false)
  assert.equal(check('desired-state', { ...valid, release_digest: 'sha256:ABC' }), false)
})

const policyOf = (change: Json): Json => {
  const valid = read('conformance/samples/desired-state.json')
  return { ...valid, trust_policy: change }
}
const digest = `sha256:${'a'.repeat(64)}`

// @obligation AC-1
void test('AC-1: a desired state names its trust policy by digest and sequence', () => {
  assert.equal(check('desired-state', policyOf({ digest, sequence: 3 })), true)
})

// @obligation AC-2
void test('AC-2: a desired state whose trust policy is anything but a digest and a sequence is refused', () => {
  const envelope = { payloadType: 'x', payload: 'e30=', signatures: [] }
  const refused: [string, Json][] = [
    ['an envelope beside digest and sequence', { digest, sequence: 3, envelope }],
    ['no sequence', { digest }],
    ['no digest', { sequence: 3 }],
    ['an empty object', {}],
    ['sequence 0', { digest, sequence: 0 }],
    ['a negative sequence', { digest, sequence: -1 }],
    ['a fractional sequence', { digest, sequence: 1.5 }],
    ['a digest off the sha256 pattern', { digest: 'sha256:short', sequence: 3 }],
    ['a policy property', { digest, sequence: 3, policy: {} }],
    ['a body property', { digest, sequence: 3, body: 'x' }],
  ]
  for (const [name, change] of refused) {
    assert.equal(check('desired-state', policyOf(change)), false, name)
  }
  assert.equal(
    check('desired-state', without(read('conformance/samples/desired-state.json'), 'trust_policy')),
    false,
  )
})
