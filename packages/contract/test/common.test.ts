import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { Ajv2020 } from 'ajv/dist/2020.js'

import { payloadTypes, refusalCodes, signatureSchemes } from '../src/signing/types.js'

type Node = Record<string, unknown>
interface Def extends Node {
  enum?: string[]
  examples?: unknown[]
  pattern?: string
  'x-open'?: boolean
  'x-reader-pattern'?: string
}

const schemaDir = fileURLToPath(new URL('../schema', import.meta.url))
const common = JSON.parse(readFileSync(join(schemaDir, 'common.json'), 'utf8')) as Node & {
  $id: string
  'x-baori-contract-version': string
  $defs: Record<string, Def>
}
const defs = common.$defs
const writtenDigest = '^sha256:[0-9a-f]{64}$'
const readDigest = '^[a-z0-9]+:[0-9a-f]{64,128}$'

const strictAjv = (): Ajv2020 => {
  const ajv = new Ajv2020({ strict: true, allErrors: true })
  ajv.addKeyword({ keyword: 'x-baori-contract-version', schemaType: 'string' })
  ajv.addKeyword({ keyword: 'x-open', schemaType: 'boolean' })
  ajv.addKeyword({ keyword: 'x-known-values', schemaType: 'array' })
  ajv.addKeyword({ keyword: 'x-reader-pattern', schemaType: 'string' })
  ajv.addSchema(common)
  return ajv
}
const ajv = strictAjv()
const valid = (def: string, value: unknown): boolean => {
  const check = ajv.getSchema(`${common.$id}#/$defs/${def}`)
  assert.ok(check, `common.json has no $defs.${def}`)
  return check(value) === true
}

const schemaFiles = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory()
      ? schemaFiles(join(dir, entry.name))
      : entry.name.endsWith('.json')
        ? [join(dir, entry.name)]
        : [],
  )

const patternsOf = (node: unknown, found: string[] = []): string[] => {
  if (Array.isArray(node)) for (const item of node) patternsOf(item, found)
  else if (typeof node === 'object' && node !== null) {
    for (const [key, value] of Object.entries(node)) {
      if ((key === 'pattern' || key === 'x-reader-pattern') && typeof value === 'string') {
        found.push(value)
      } else patternsOf(value, found)
    }
  }
  return found
}

const nonce = 'q2v7mF0xYp3LkT9wZbN4cA'
const sha = (hex: string): string => `sha256:${hex.repeat(64)}`
const freshness = {
  issued_at: '2026-11-25T14:57:56Z',
  expires_at: '2026-11-25T15:57:56Z',
  nonce,
  sequence: 1,
}

// @obligation SEAM-common
void test('SEAM-common: common.json carries its v1 id and contract version and compiles in strict AJV', () => {
  assert.equal(common.$id, 'https://baori.ai/schema/common/v1.json')
  assert.equal(common['x-baori-contract-version'], '1.0.0')
  assert.doesNotThrow(() => strictAjv().compile({ $ref: `${common.$id}#/$defs/dsseEnvelope` }))
  for (const name of Object.keys(defs)) {
    assert.ok(ajv.getSchema(`${common.$id}#/$defs/${name}`), `$defs.${name} compiles`)
  }
})

// @obligation SEAM-common
void test('SEAM-common: every example in common.json passes its definition', () => {
  let seen = 0
  for (const [name, def] of Object.entries(defs)) {
    for (const example of def.examples ?? []) {
      seen += 1
      assert.ok(valid(name, example), `${name} example ${JSON.stringify(example)}`)
    }
  }
  assert.ok(seen >= 12, `only ${String(seen)} examples`)
})

// @obligation SEAM-common
void test('SEAM-common: ids, times, money, freshness and envelopes refuse the wrong shape', () => {
  const ulid = '01M89HTRXP29V1Q0SWGP814FR5'
  assert.ok(valid('ulid', ulid))
  assert.equal(valid('ulid', ulid.toLowerCase()), false, 'a ULID is written in uppercase')
  assert.equal(valid('ulid', `8${ulid.slice(1)}`), false, 'a ULID starts at 7 or below')
  for (const [def, prefix] of [
    ['caseId', 'C-'],
    ['releaseId', 'R-'],
    ['receiptId', 'RC-'],
    ['projectId', 'P-'],
  ] as const) {
    assert.ok(valid(def, `${prefix}${ulid}`), def)
    assert.equal(valid(def, ulid), false, `${def} without its prefix`)
    assert.equal(valid(def, `X-${ulid}`), false, `${def} with another prefix`)
  }
  assert.ok(valid('utcTime', '2026-11-25T14:57:56.123456789Z'))
  assert.equal(valid('utcTime', '2026-11-25T14:57:56+00:00'), false, 'a time ends in Z')
  assert.equal(valid('money', { amount_minor: 12.5, currency: 'EUR' }), false, 'minor units')
  assert.equal(valid('money', { amount_minor: 1, currency: 'eur' }), false, 'ISO 4217')
  assert.equal(valid('inertText', 'x'.repeat(2001)), false, 'inert text has a safety limit')
  assert.ok(valid('freshness', freshness))
  assert.equal(valid('freshness', { ...freshness, sequence: 0 }), false, 'sequence starts at 1')
  assert.equal(valid('freshness', { ...freshness, nonce: nonce.slice(1) }), false, '128 bits')
  assert.equal(valid('freshness', { ...freshness, nonce: `${nonce}+/` }), false, 'base64url')
  assert.equal(valid('freshness', { ...freshness, nonce: undefined }), false, 'nonce is required')
  const envelope = {
    payloadType: 'application/vnd.baori.release.v1+json',
    payload: 'e30=',
    signatures: [{ keyid: 'k1', sig: 'AAAA' }],
  }
  assert.ok(valid('dsseEnvelope', envelope))
  assert.equal(valid('dsseEnvelope', { ...envelope, signatures: [] }), false, 'zero signatures')
  assert.equal(valid('dsseEnvelope', { ...envelope, payload: 'e30' + '-' }), false, 'base64')
  assert.equal(valid('dsseEnvelope', { ...envelope, alg: 'ES256' }), false, 'no algorithm field')
  assert.equal(
    valid('keyEntry', { keyid: 'k1', scheme: 'ed25519', public_key: '' }),
    false,
    'scheme is one of common.json',
  )
  assert.ok(
    valid('trustedRootRef', { serial: 2, expires_at: freshness.expires_at, digest: sha('a') }),
  )
  assert.equal(
    valid('trustedRootRef', { serial: 0, expires_at: freshness.expires_at, digest: sha('a') }),
    false,
    'serial starts at 1',
  )
  assert.ok(
    valid('sigstoreBundleRef', {
      digest: sha('b'),
      media_type: 'application/vnd.dev.sigstore.bundle.v0.3+json',
    }),
  )
})

// @obligation AC-15
void test('AC-15: one digest, portable patterns', () => {
  const digest: Def | undefined = defs.digest
  assert.equal(digest?.pattern, writtenDigest)
  assert.equal(digest['x-reader-pattern'], readDigest)
  assert.ok(valid('digest', sha('0')))
  assert.equal(valid('digest', `sha512:${'0'.repeat(128)}`), false, 'a writer writes sha256')
  assert.equal(valid('digest', `sha256:${'A'.repeat(64)}`), false, 'lowercase hex')
  const reader = new RegExp(readDigest, 'u')
  assert.ok(reader.test(`sha512:${'0'.repeat(128)}`), 'a reader accepts a later algorithm')
  assert.equal(reader.test(`sha256:${'0'.repeat(63)}`), false)

  // Schemas whose bytes predate common.json and keep an inline sha256 pattern.
  const predating = new Set([
    'verified.json',
    'events.json',
    'tools.json',
    'protocol/desired-state.json',
  ])
  const re2Only = /\(\?[=!<]|\\[1-9]|\\k</u
  for (const file of schemaFiles(schemaDir)) {
    const name = relative(schemaDir, file).split('\\').join('/')
    const patterns = patternsOf(JSON.parse(readFileSync(file, 'utf8')))
    for (const pattern of patterns) {
      assert.doesNotThrow(() => new RegExp(pattern, 'u'), `${name}: ${pattern} is ECMAScript`)
      assert.equal(
        re2Only.test(pattern),
        false,
        `${name}: ${pattern} has no lookaround or backreference`,
      )
    }
    if (name !== 'common.json' && !predating.has(name)) {
      assert.equal(
        patterns.includes(writtenDigest),
        false,
        `${name} writes its own digest pattern; refer to common.json#/$defs/digest instead.`,
      )
    }
  }
})

// @obligation AC-16
void test('AC-16: one vocabulary', () => {
  assert.deepEqual([...payloadTypes], defs.payloadType?.enum)
  assert.deepEqual([...refusalCodes], defs.signatureRefusal?.enum)
  assert.deepEqual([...signatureSchemes], defs.signatureScheme?.enum)
  assert.deepEqual([...refusalCodes].sort(), [
    'changed-bytes',
    'identity-mismatch',
    'identity-name-only',
    'jws-refused',
    'malformed-envelope',
    'trusted-root-expired',
    'trusted-root-older',
    'unsupported-key',
    'wrong-key',
    'wrong-payload-type',
  ])
  const c9 = payloadTypes.filter((type) => type.startsWith('application/vnd.baori.c9.'))
  assert.equal(c9.length, 9)
  for (const type of payloadTypes) {
    assert.match(type, /^application\/vnd\.baori\.(c9\.)?[a-z-]+\.v1\+json$/u)
  }
  for (const name of ['payloadType', 'signatureRefusal', 'signatureScheme']) {
    assert.equal(defs[name]?.['x-open'], true, `${name} is an open enum for readers`)
  }
})
