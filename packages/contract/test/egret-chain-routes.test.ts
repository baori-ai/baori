import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkPolicyUpload, checkViewLink, readPolicyUpload, readViewLink } from '../src/index.js'
import { newAjv } from '../src/validate.js'

type Json = Record<string, unknown>
const schema = (name: string): Json =>
  JSON.parse(readFileSync(new URL(`../schema/${name}.json`, import.meta.url), 'utf8')) as Json

const operation = (document: Json): Json => {
  const paths = document.paths as Record<string, { put: Json }>
  const [route] = Object.keys(paths)
  return { route, ...(paths[route ?? '']?.put ?? {}) }
}
const refusals = (document: Json): Record<string, string[]> => {
  const responses = operation(document).responses as Record<string, Json>
  return Object.fromEntries(
    Object.entries(responses)
      .filter(([, answer]) => Array.isArray(answer['x-baori-refusals']))
      .map(([status, answer]) => [status, answer['x-baori-refusals'] as string[]]),
  )
}
const limitOf = (document: Json): unknown =>
  (operation(document).requestBody as Json)['x-baori-max-body-bytes']

// @obligation AC-34
void test('AC-34: the policy upload route answers its frozen refusal codes and caps the body at 256 KiB', () => {
  const policy = schema('policy-upload')
  assert.equal(operation(policy).route, '/_baori/v1/policies/{digest}')
  assert.equal(limitOf(policy), 262144)
  assert.deepEqual(refusals(policy), {
    '400': ['digest-mismatch', 'bad-bundle', 'wrong-media-type'],
    '403': ['signer-not-trusted'],
    '409': ['chain-refused'],
    '413': ['body-too-large'],
    '429': ['too-many-uploads'],
  })
  const body = ((policy.components as Json).schemas as Json).Refusal as Json
  assert.deepEqual(body.required, ['code', 'sentence'])
  assert.deepEqual(
    ((body.properties as Json).code as Json).enum,
    Object.values(refusals(policy)).flat(),
  )
})

// @obligation AC-34
void test('AC-34: the source upload route keeps its codes and its 2 GiB limit', () => {
  const source = schema('source-upload')
  assert.equal(operation(source).route, '/_baori/v1/sources/{source_digest}')
  assert.equal(limitOf(source), 2147483648)
  assert.deepEqual(refusals(source), {
    '400': ['digest-mismatch', 'bad-bundle', 'wrong-media-type'],
    '403': ['signer-not-trusted'],
    '413': ['body-too-large'],
    '429': ['too-many-uploads'],
  })
})

// @obligation AC-34
void test('AC-34: a policy upload request is checked before the body is read', () => {
  const digest = `sha256:${'a'.repeat(64)}`
  const request = { digest, content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json' }
  assert.ok(checkPolicyUpload(request).ok)
  assert.ok(checkPolicyUpload({ ...request, content_length: 262144 }).ok)
  assert.equal(checkPolicyUpload({ ...request, content_length: 262145 }).ok, false)
  assert.equal(checkPolicyUpload({ ...request, digest: 'a'.repeat(64) }).ok, false)
  assert.equal(checkPolicyUpload({ ...request, content_type: 'application/json' }).ok, false)
  assert.ok(readPolicyUpload({ ...request, later: true }).ok)
})

// @obligation AC-34
void test('AC-34: every policy upload refusal example is a valid refusal body for its status', () => {
  const policy = schema('policy-upload')
  const refusal = newAjv().compile(((policy.components as Json).schemas as Json).Refusal as Json)
  const examples = JSON.parse(
    readFileSync(new URL('../examples/policy-upload/refusals.json', import.meta.url), 'utf8'),
  ) as { status: number; body: { code: string; chain_code?: string } }[]
  const byStatus = refusals(policy)
  for (const { status, body } of examples) {
    assert.ok(refusal(body), body.code)
    assert.ok(
      byStatus[String(status)]?.includes(body.code) === true,
      `${String(status)} ${body.code}`,
    )
    assert.equal(body.chain_code !== undefined, body.code === 'chain-refused', body.code)
  }
  assert.deepEqual(
    examples.map(({ body }) => body.code),
    Object.values(byStatus).flat(),
  )
  assert.equal(refusal({ code: 'chain-refused', sentence: 'x', chain_code: 'release-road' }), false)
})

const examplesOf = (folder: string, name: string): unknown =>
  JSON.parse(readFileSync(new URL(`../examples/${folder}/${name}`, import.meta.url), 'utf8'))

// @obligation UE-06
// @obligation AC-8
void test('UE-06 AC-8: every road upload refusal example is a valid refusal body for its status, one per code', () => {
  for (const name of ['desired-upload', 'people-upload', 'trusted-root-upload']) {
    const road = schema(name)
    const refusal = newAjv().compile(((road.components as Json).schemas as Json).Refusal as Json)
    const examples = examplesOf(name, 'refusals.json') as {
      status: number
      body: { code: string }
    }[]
    const byStatus = refusals(road)
    for (const { status, body } of examples) {
      assert.ok(refusal(body), `${name} ${body.code}`)
      assert.ok(byStatus[String(status)]?.includes(body.code) === true, `${name} ${body.code}`)
    }
    assert.deepEqual(
      examples.map(({ body }) => body.code),
      Object.values(byStatus).flat(),
      name,
    )
    assert.equal(refusal({ code: 'chain-refused', sentence: 'x' }), false, name)
  }
})

// @obligation UE-06
// @obligation AC-8
void test('UE-06 AC-8 EF-01: the viewing link example shows names, and the retired changes purpose is refused', () => {
  const link = examplesOf('view-link', 'names.json') as Record<string, unknown>
  assert.ok(checkViewLink(link).ok)
  const read = readViewLink(link)
  assert.ok(read.ok)
  assert.equal(read.value.purpose, 'names')
  assert.equal(checkViewLink({ ...link, purpose: 'changes' }).ok, false)
  assert.equal(readViewLink({ ...link, purpose: 'changes' }).ok, false)
})
