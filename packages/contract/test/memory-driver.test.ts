import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  checkMemoryCall,
  explain,
  memoryCalls,
  memoryFormat,
  schemaIds,
  schemas,
} from '../src/index.js'

type Message = Record<string, unknown>
interface Def {
  oneOf?: { $ref: string }[]
  enum?: string[]
  properties?: { call?: { const?: string } }
}

const here = dirname(fileURLToPath(import.meta.url))
const lines = (): Message[] =>
  readFileSync(join(here, '..', 'examples', 'memory', 'wire.jsonl'), 'utf8')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line) as Message)
const defs = schemas.memoryDriver.$defs as Record<string, Def>
const callsOf = (union: string): string[] =>
  (defs[union]?.oneOf ?? []).map(({ $ref }) => {
    const call = defs[$ref.replace('#/$defs/', '')]?.properties?.call?.const
    return call ?? ''
  })
const first = (name: string): Message => {
  const found = lines().find((line) => line.call === name)
  assert.ok(found, name)
  return found
}

void test('AC-65: the memory wire has exactly the eight calls get, putIfVersion, delete, deleteSubject, listSubject, scanExpired, count and scanRelock', () => {
  const eight = [
    'get',
    'putIfVersion',
    'delete',
    'deleteSubject',
    'listSubject',
    'scanExpired',
    'count',
    'scanRelock',
  ]
  assert.deepEqual([...memoryCalls], [...eight])
  assert.deepEqual(defs.memoryCall?.enum, [...memoryCalls])
  assert.deepEqual(callsOf('memoryRequest'), [...memoryCalls])
  assert.deepEqual([...new Set(callsOf('memoryAnswer'))].sort(), ['', ...memoryCalls].sort())
})

void test('FR-5: every example message of the memory wire is valid at memory: 1', () => {
  assert.equal(memoryFormat, 1)
  assert.equal(schemaIds.memoryDriver, (schemas.memoryDriver as { $id: string }).$id)
  for (const line of lines()) {
    const result = checkMemoryCall(line)
    assert.ok(result.ok, result.ok ? '' : `${JSON.stringify(line)}: ${explain(result.problems)}`)
  }
})

void test('FR-5: putIfVersion carries the expected version and answers stored or a distinct conflict', () => {
  const put = first('putIfVersion')
  const { expected, ...unversioned } = put
  assert.equal(expected, 0)
  assert.equal(checkMemoryCall(unversioned).ok, false)
  const answer = { memory: 1, call: 'putIfVersion', version: 2 }
  assert.equal(checkMemoryCall({ ...answer, outcome: 'conflict' }).ok, true)
  assert.equal(checkMemoryCall({ ...answer, outcome: 'overwritten' }).ok, false)
})

void test('FR-6: a message of another wire version or an unknown call is refused', () => {
  assert.equal(checkMemoryCall({ memory: 2, driver: 'fake', durable: false }).ok, false)
  assert.equal(checkMemoryCall({ ...first('get'), memory: 2 }).ok, false)
  assert.equal(checkMemoryCall({ ...first('get'), call: 'update' }).ok, false)
  assert.equal(checkMemoryCall({ memory: 1, driver: 'fake' }).ok, false)
})

void test('FR-7: a record key needs the tenant, the memory, the subject kind and a keyed digest', () => {
  const get = first('get') as { key: Message }
  for (const field of ['tenant', 'memory', 'subjectKind', 'subjectDigest']) {
    const key = { ...get.key }
    Reflect.deleteProperty(key, field)
    assert.equal(checkMemoryCall({ ...get, key }).ok, false, field)
  }
  const plain = { ...get, key: { ...get.key, subjectDigest: 'c-42' } }
  assert.equal(checkMemoryCall(plain).ok, false)
  assert.equal(checkMemoryCall({ ...get, key: { ...get.key, subjectId: 'c-42' } }).ok, false)
})

void test('FR-8: a stored record carries the guard envelope and refuses an unknown field in it', () => {
  const put = first('putIfVersion') as { body: { envelope: Message } }
  const { envelope } = put.body
  assert.equal(checkMemoryCall(put).ok, true)
  for (const field of ['written', 'run', 'agent', 'agentVersion', 'trust', 'ops']) {
    const without = { ...envelope }
    Reflect.deleteProperty(without, field)
    assert.equal(checkMemoryCall({ ...put, body: { ...put.body, envelope: without } }).ok, false)
  }
  const trust = { ...envelope, trust: { lastTopic: 'maybe' } }
  assert.equal(checkMemoryCall({ ...put, body: { ...put.body, envelope: trust } }).ok, false)
  const extra = { ...envelope, tenant: 'other' }
  assert.equal(checkMemoryCall({ ...put, body: { ...put.body, envelope: extra } }).ok, false)
})

void test('FR-26: a failed call is its own answer, never an empty one', () => {
  const failed = { memory: 1, call: 'get', error: { reason: 'unavailable', message: 'down' } }
  assert.equal(checkMemoryCall(failed).ok, true)
  assert.equal(checkMemoryCall({ ...failed, record: first('listSubject') }).ok, false)
  assert.equal(checkMemoryCall({ ...failed, error: { reason: 'gone', message: 'x' } }).ok, false)
})
