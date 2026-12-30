import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkGateRequest,
  checkGateUpload,
  conformanceFixtures,
  fixtureVerdict,
  gateRequestProblems,
  gateRequestSeconds,
  readGateRequest,
} from '../src/index.js'
import { defChecker } from '../src/pinning/fixtures.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json
const operationsOf = (schema: Json): string[] =>
  (schema.properties as Record<string, { enum: string[] }>).operation?.enum ?? []
const operations = operationsOf(read('schema/gate-request.json'))
const samples = conformanceFixtures().filter(({ contract }) => contract === 'gate-request')
const of = (kind: string) => samples.filter((sample) => sample.kind === kind)
const parts = (read('schema/gate-upload.json').components as { schemas: Record<string, Json> })
  .schemas

void test('AC-55: every operation has a pass sample, and each reads as its file says', () => {
  assert.deepEqual(
    of('pass')
      .map(({ value }) => (value as Json).operation)
      .sort(),
    [...operations].sort(),
  )
  for (const { name, value } of of('pass')) {
    assert.equal(checkGateRequest(value).ok, true, name)
    assert.equal(readGateRequest(value).ok, true, name)
  }
})

void test('AC-55: an unknown field, a wrong value, a missing server, a long window and an account, ARN or address are refused', () => {
  const names = of('fail').map(({ name }) => name)
  for (const required of [
    'unknown-field',
    'value-on-an-operation-with-none',
    'no-server',
    'window-over-300-seconds',
    'account-as-value',
    'arn-as-value',
    'address-as-value',
  ])
    assert.ok(names.includes(required), required)
  for (const { name, value, expect } of of('fail')) {
    assert.equal(checkGateRequest(value).ok, false, name)
    assert.equal(fixtureVerdict('gate-request', value, 'reader'), expect.reader, name)
  }
})

void test('AC-55: a window is held to 300 seconds to the millisecond', () => {
  const live = (expires_at: string) =>
    gateRequestProblems({ issued_at: '2026-12-30T10:00:00Z', expires_at }).length === 0
  assert.equal(gateRequestSeconds, 300)
  assert.equal(live('2026-12-30T10:05:00Z'), true)
  assert.equal(live('2026-12-30T10:05:00.001Z'), false)
  assert.equal(live('2026-12-30T10:00:00Z'), false)
  assert.equal(live('2026-12-30T10:61:00Z'), false)
})

void test('AC-55: every example of a gate request passes and together they show every choice', () => {
  const files = readdirSync(new URL('../examples/gate-request/', import.meta.url))
  const examples = files.map((file) => read(`examples/gate-request/${file}`))
  for (const example of examples)
    assert.equal(checkGateRequest(example).ok, true, String(example.operation))
  const shown = examples.flatMap(({ values }) => Object.values((values ?? {}) as Json))
  for (const choice of ['pause', 'stay_awake', 'keep', 'cancel']) assert.ok(shown.includes(choice))
})

void test('AC-55: the route lists each refusal once with an example, and an answer never holds an ARN', () => {
  const upload = {
    location: 'eu-main',
    content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json',
  }
  assert.equal(checkGateUpload(upload).ok, true)
  assert.equal(checkGateUpload({ ...upload, content_length: 65_537 }).ok, false)
  const paths = read('schema/gate-upload.json').paths as Record<string, { post: Json }>
  const route = paths['/_baori/v1/locations/{location}/operations']?.post
  const listed = Object.values((route?.responses ?? {}) as Record<string, Json>).flatMap(
    (response) => (response['x-baori-refusals'] ?? []) as string[],
  )
  const refusal = defChecker('gate-upload', 'Refusal', 'writer')
  const refusals = read('examples/gate-upload/refusals.json') as unknown as { body: Json }[]
  for (const { body } of refusals) assert.ok(refusal(body), String(body.code))
  assert.deepEqual(
    refusals.map(({ body }) => body.code),
    listed,
  )
  assert.equal(new Set(listed).size, listed.length)
  const answer = defChecker('gate-upload', 'OperationAnswer', 'writer')
  const answers = read('examples/gate-upload/answers.json') as unknown as Json[]
  for (const one of answers) assert.ok(answer(one), String(one.operation))
  assert.deepEqual(
    [...new Set(answers.map(({ operation }) => operation))].sort(),
    [...operations].sort(),
  )
  assert.deepEqual(operationsOf(parts.OperationAnswer ?? {}), operations)
  const arn = { kept: [{ kind: 'bucket', name: 'arn:aws:s3:::baori' }] }
  assert.equal(answer({ ...answers[0], result: arn }), false)
})
