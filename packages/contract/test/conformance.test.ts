import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import { inputOf, verdictOf, type Kit, type Verdict } from '../src/pinning/conformance.js'
import { signEnvelope } from '../src/signing/index.js'
import { loadSchema, newAjv } from '../src/validate.js'

const read = (path: string): unknown =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8'))
const kit = read('conformance/kit.json') as Kit
const valid = kit.cases.find((one) => one.name === 'valid')
const validInput = valid === undefined ? '' : inputOf(valid)
const payloadOf = (input: string): Record<string, unknown> =>
  JSON.parse(
    Buffer.from((JSON.parse(input) as { payload: string }).payload, 'base64').toString(),
  ) as Record<string, unknown>

/** Signs a payload with a fresh key that the returned kit pins in place of the kit's own. */
const selfSigned = (payload: unknown): { kit: Kit; input: string } => {
  const { privateKey, publicKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  const bytes = Buffer.from(typeof payload === 'string' ? payload : JSON.stringify(payload))
  const envelope = signEnvelope(kit.payload_type, bytes, {
    keyid: 'k',
    scheme: 'ecdsa-p256-sha256',
    privateKey,
  })
  const public_key = publicKey.export({ format: 'pem', type: 'spki' })
  return {
    kit: { ...kit, keys: [{ keyid: 'k', scheme: 'ecdsa-p256-sha256', public_key }] },
    input: JSON.stringify(envelope),
  }
}

// @obligation AC-54
void test('I4-c AC-54: C9 kit on DSSE: every case gives its verdict, code and class', async () => {
  const names = kit.cases.map((one) => one.name)
  for (const required of [
    'valid',
    'wrong-key',
    'changed-bytes',
    'document-shape',
    'off-list-action',
    'replay',
    'wrong-payload-type',
    'jws',
  ]) {
    assert.ok(names.includes(required), `the kit has no ${required} case`)
  }
  for (const one of kit.cases) {
    const want: Verdict =
      one.verdict === 'accept'
        ? { verdict: 'accept' }
        : { verdict: 'refuse', code: one.code ?? 'document-shape', class: one.class ?? 'document' }
    assert.deepEqual(await verdictOf(kit, inputOf(one)), want, one.name)
  }
})

// @obligation AC-54
void test('I4-c AC-54: a payload that is not JSON, issued in the future or expired past the skew is a document refusal', async () => {
  const payload = payloadOf(validInput)
  const now = Date.parse(kit.now)
  const at = (ms: number): string => new Date(now + ms).toISOString().replace('.000Z', 'Z')
  const cases: [unknown, string][] = [
    ['not json', 'malformed-envelope'],
    [{ ...payload, issued_at: at(61_000), expires_at: at(120_000) }, 'document-window'],
    [{ ...payload, issued_at: at(-3_600_000), expires_at: at(-61_000) }, 'document-window'],
  ]
  for (const [value, code] of cases) {
    const signed = selfSigned(value)
    const verdict = await verdictOf(signed.kit, signed.input)
    assert.equal(verdict.verdict === 'refuse' ? verdict.code : 'accepted', code)
  }
  const edge = selfSigned({ ...payload, issued_at: at(60_000), expires_at: at(120_000) })
  assert.deepEqual(
    await verdictOf(edge.kit, edge.input),
    { verdict: 'accept' },
    'within the 60 second skew',
  )
})

// @obligation AC-53
void test('I4-c AC-53: every protocol schema is closed at contract version 1, its sample passes and an extra field is refused', () => {
  const ajv = newAjv()
  ajv.addSchema(loadSchema('common.json'))
  const names = readdirSync(new URL('../schema/protocol/', import.meta.url)).map((file) =>
    file.replace(/\.json$/u, ''),
  )
  const schemas = names.map((name) => loadSchema(`protocol/${name}.json`))
  for (const schema of schemas) ajv.addSchema(schema)
  assert.equal(names.length, 10)
  for (const [index, name] of names.entries()) {
    const schema = schemas[index] ?? {}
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
