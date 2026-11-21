import assert from 'node:assert/strict'
import { generateKeyPairSync, sign } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { tokenOf, verdictOf, type Kit } from '../src/pinning/conformance.js'
import { protocolNames, protocolSchemas } from '../src/index.js'
import { newAjv } from '../src/validate.js'

const read = (path: string): unknown =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8'))
const kit = read('conformance/kit.json') as Kit
const b64 = (value: unknown): string => Buffer.from(JSON.stringify(value)).toString('base64url')
const payloadOf = (token: string): Record<string, unknown> =>
  JSON.parse(Buffer.from(token.split('.')[1] ?? '', 'base64url').toString('utf8')) as Record<
    string,
    unknown
  >
const first = kit.cases[0]
const validToken = first === undefined ? '' : tokenOf(first)

const resign = (header: Record<string, unknown>, payload: unknown): string => {
  const { privateKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  const signed = `${b64(header)}.${typeof payload === 'string' ? Buffer.from(payload).toString('base64url') : b64(payload)}`
  const signature = sign('sha256', Buffer.from(signed), {
    key: privateKey,
    dsaEncoding: 'ieee-p1363',
  })
  return `${signed}.${signature.toString('base64url')}`
}

const selfSigned = (payload: unknown): { kit: Kit; token: string } => {
  const { privateKey, publicKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  const jwk = publicKey.export({ format: 'jwk' })
  const body =
    typeof payload === 'string' ? Buffer.from(payload).toString('base64url') : b64(payload)
  const signed = `${b64({ alg: 'ES256', kid: 'k' })}.${body}`
  const signature = sign('sha256', Buffer.from(signed), {
    key: privateKey,
    dsaEncoding: 'ieee-p1363',
  })
  return {
    kit: {
      ...kit,
      keys: { keys: [{ kid: 'k', kty: 'EC', crv: 'P-256', x: jwk.x ?? '', y: jwk.y ?? '' }] },
    },
    token: `${signed}.${signature.toString('base64url')}`,
  }
}

// @obligation AC-49
void test('AC-49: the TS runner gives each kit fixture its stated verdict', () => {
  assert.deepEqual(
    kit.cases.map((one) => one.name),
    ['valid', 'wrong-signature', 'older-document', 'off-list-action', 'replay'],
  )
  for (const one of kit.cases) {
    const want =
      one.verdict === 'accept' ? { verdict: 'accept' } : { verdict: 'refuse', code: one.code }
    assert.deepEqual(verdictOf(kit, tokenOf(one)), want, one.name)
  }
})

// @obligation AC-49
void test('AC-49: a malformed token, a foreign header or an unknown key is a signature refusal', () => {
  const [head = '', body = '', signature = ''] = validToken.split('.')
  for (const token of [
    'one.two',
    `${head}.${body}.${signature}.extra`,
    `${b64({ alg: 'ES256', kid: 'egret-document-1', jku: 'https://x' })}.${body}.${signature}`,
    `${b64({ alg: 'HS256', kid: 'egret-document-1' })}.${body}.${signature}`,
    resign({ alg: 'ES256', kid: 'unknown' }, payloadOf(validToken)),
    `${head}.${body}.AAAA`,
    `!!!.${body}.${signature}`,
  ]) {
    assert.deepEqual(verdictOf(kit, token), { verdict: 'refuse', code: 'signature' }, token)
  }
})

// @obligation AC-49
void test('AC-49: a payload that is not JSON, breaks the schema or is outside its window is a document refusal', () => {
  const payload = payloadOf(validToken)
  const cases: unknown[] = [
    'not json',
    { ...payload, extra: true },
    { ...payload, exp: kit.now - 1 },
    { ...payload, nbf: kit.now + 1 },
  ]
  for (const value of cases) {
    const signed = selfSigned(value)
    assert.deepEqual(verdictOf(signed.kit, signed.token), { verdict: 'refuse', code: 'document' })
  }
  const noWindow = Object.fromEntries(
    Object.entries(payload).filter(([key]) => key !== 'exp' && key !== 'nbf'),
  )
  const open = selfSigned(noWindow)
  assert.deepEqual(verdictOf(open.kit, open.token), { verdict: 'accept' })
})

// @obligation AC-48
void test('AC-48: every protocol schema is closed at contract version 1, its sample passes and an extra field is refused', () => {
  const ajv = newAjv()
  for (const schema of Object.values(protocolSchemas)) ajv.addSchema(schema)
  assert.equal(protocolNames.length, 8)
  for (const name of protocolNames) {
    const schema = protocolSchemas[name] ?? {}
    assert.equal(schema.additionalProperties, false, name)
    const props = schema.properties as { contract_version: { const: string } }
    assert.equal(props.contract_version.const, '1', name)
    assert.ok((schema.required as string[]).includes('contract_version'), name)
    const check = ajv.getSchema(String(schema.$id))
    const sample = read(`conformance/samples/${name}.json`) as Record<string, unknown>
    assert.ok(check !== undefined, name)
    assert.equal(check(sample), true, `${name}: ${JSON.stringify(check.errors)}`)
    assert.equal(check({ ...sample, extra: 1 }), false, name)
    assert.equal(check({ ...sample, contract_version: '2' }), false, name)
  }
})
