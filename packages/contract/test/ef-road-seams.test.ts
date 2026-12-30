import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkPullRequest,
  checkRollbackRequest,
  checkRunLog,
  checkRunLogRead,
  readPullRequest,
  readRollbackRequest,
  readRunLog,
  readRunLogRead,
  schemaVersions,
} from '../src/index.js'
import { payloadTypes } from '../src/signing/index.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json

const without = (doc: Json, key: string): Json =>
  Object.fromEntries(Object.entries(doc).filter(([name]) => name !== key))

/** The two new signed road documents: route, body limit and refusals (FR-2, FR-3). */
const roads: [string, string, string[]][] = [
  [
    'pull-request',
    'PUT /_baori/v1/releases/{digest}/pull',
    [
      'signer-not-trusted',
      'pull-not-person',
      'pull-unknown-release',
      'pull-serving-release',
      'pull-expired',
      'pull-policy-changed',
      'pull-not-serving',
    ],
  ],
  [
    'run-log-read',
    'POST /_baori/v1/environments/{environment}/run-log',
    ['run-log-unsigned', 'run-log-not-allowed', 'run-log-expired', 'run-log-replay'],
  ],
]

void test('EF-01: pull and run log read carry their route, refusals and body limit, published at 1.0.0', () => {
  for (const [name, route, codes] of roads) {
    const schema = read(`schema/${name}.json`)
    assert.equal(schema['x-baori-route'], route, name)
    assert.equal(schema['x-baori-max-body-bytes'], 65536, name)
    const refusals = schema['x-baori-refusals'] as string[]
    for (const code of [...codes, 'bad-bundle', 'body-too-large', 'too-many-uploads']) {
      assert.ok(refusals.includes(code), `${name} refuses with ${code}`)
    }
  }
  for (const name of ['pull-request.json', 'run-log-read.json', 'run-log.json']) {
    assert.deepEqual(schemaVersions[name], {
      ...schemaVersions[name],
      version: '1.0.0',
      mark: 'published',
    })
  }
  for (const type of [
    'application/vnd.baori.pull-request.v1+json',
    'application/vnd.baori.run-log-read.v1+json',
  ]) {
    assert.ok((payloadTypes as readonly string[]).includes(type), type)
  }
})

void test('EF-01: a rollback request needs expires_at and the serving release, and keeps its sequence', () => {
  const rollback = read('conformance/rollback-request/pass/request.json')
  assert.ok(checkRollbackRequest(rollback).ok)
  assert.ok(readRollbackRequest(rollback).ok)
  for (const key of ['expires_at', 'serving_release_digest', 'sequence']) {
    assert.equal(checkRollbackRequest(without(rollback, key)).ok, false, key)
    assert.equal(readRollbackRequest(without(rollback, key)).ok, false, key)
  }
  assert.equal(checkRollbackRequest({ ...rollback, expires_at: 'in five minutes' }).ok, false)
  const refusals = read('schema/rollback-request.json')['x-baori-refusals'] as string[]
  for (const code of ['rollback-target-pulled', 'rollback-expired', 'rollback-not-serving']) {
    assert.ok(refusals.includes(code), code)
  }
})

void test('EF-01: a pull request is shaped like a rollback request, with no sequence and nothing else', () => {
  const pull = read('conformance/pull-request/pass/pull.json')
  assert.ok(checkPullRequest(pull).ok)
  assert.ok(readPullRequest(pull).ok)
  for (const key of ['release_digest', 'serving_release_digest', 'expires_at', 'policy_digest']) {
    assert.equal(checkPullRequest(without(pull, key)).ok, false, key)
  }
  assert.equal(checkPullRequest({ ...pull, sequence: 1 }).ok, false)
  assert.ok(readPullRequest({ ...pull, sequence: 1 }).ok)
  assert.equal(checkPullRequest({ ...pull, contract_version: '2' }).ok, false)
})

void test('EF-01: a run log read is limited to 50 runs and carries a nonce and an expiry', () => {
  const ask = read('conformance/run-log-read/pass/read.json')
  assert.ok(checkRunLogRead(ask).ok)
  assert.ok(readRunLogRead(ask).ok)
  assert.ok(checkRunLogRead({ ...ask, limit: 50, run_id: 'run-1', since: 'c-1' }).ok)
  assert.equal(checkRunLogRead({ ...ask, limit: 51 }).ok, false)
  assert.equal(checkRunLogRead({ ...ask, limit: 0 }).ok, false)
  assert.equal(checkRunLogRead({ ...ask, nonce: 'short' }).ok, false)
  assert.equal(checkRunLogRead(without(ask, 'expires_at')).ok, false)
})

void test('EF-01: a run log keeps a service answer only in test, as outside text of at most 2 KiB', () => {
  const testLog = read('conformance/run-log/pass/test-env.json')
  assert.ok(checkRunLog(testLog).ok)
  assert.ok(readRunLog(testLog).ok)
  assert.ok(checkRunLog(read('conformance/run-log/pass/production-metadata.json')).ok)
  const production = read('conformance/run-log/fail/production-body.json')
  assert.equal(checkRunLog(production).ok, false)
  assert.equal(readRunLog(production).ok, false)
  assert.equal(checkRunLog(read('conformance/run-log/fail/answer-over-2048.json')).ok, false)
  assert.equal(checkRunLog(read('conformance/run-log/fail/over-200-steps.json')).ok, false)
})

void test('EF-01: connector test_key_help is optional plain text of at most 500 characters', () => {
  const schema = read('schema/connector.json')
  const help = (schema.properties as Record<string, Json | undefined>).test_key_help
  assert.ok(help)
  assert.equal(help.type, 'string')
  assert.equal(help.maxLength, 500)
  assert.ok(!(schema.required as string[]).includes('test_key_help'))
})
