import assert from 'node:assert/strict'
import { test } from 'node:test'

import { BuildError } from '../src/errors/BuildError.js'
import { compileConnections } from '../src/connections/compile-connections.js'
import type { ConnectionSpec } from '../src/connections/define-connections.js'

const file = 'config/connections.ts'
const desk = (live?: unknown): ConnectionSpec =>
  ({
    driver: 'openapi',
    spec: 'specs/desk.json',
    hosts: ['api.desk.example'],
    ...(live === undefined ? {} : { live }),
  }) as unknown as ConnectionSpec
const compiled = (spec: ConnectionSpec): unknown =>
  compileConnections([{ file, connection: 'desk', spec }]).connections.desk
const refusal = (live: unknown): string => {
  try {
    compiled(desk(live))
  } catch (error) {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'connection-bad-setting')
    return error.message
  }
  return assert.fail('the policy compiled')
}

void test('AC-40: a connection that declares no live policy compiles unchanged', () => {
  assert.deepEqual(compiled(desk()), {
    driver: 'openapi',
    settings: { spec: 'specs/desk.json' },
    env: [],
    hosts: ['api.desk.example'],
  })
})

void test('AC-40: a live policy within its bounds is compiled into the connection', () => {
  const live = {
    timeout: '10s',
    retries: 0,
    maxAnswer: 2048,
    ports: [443, 8443],
    idempotencyHeader: 'Idempotency-Key',
  }
  assert.deepEqual((compiled(desk(live)) as { live: unknown }).live, live)
})

void test('AC-40: a timeout above the ceiling is refused with its sentence', () => {
  assert.equal(
    refusal({ timeout: '6m' }),
    'Connection desk in config/connections.ts has live.timeout above 5m. Keep it at 5m or below.',
  )
  assert.match(refusal({ timeout: 'soon' }), /live\.timeout that is no duration/u)
  assert.match(refusal({ timeout: '0s' }), /live\.timeout 0/u)
})

void test('AC-40: a port outside 1 to 65535 is refused with its sentence', () => {
  assert.equal(
    refusal({ ports: [443, 70000] }),
    'Connection desk in config/connections.ts has the live port 70000, outside 1 to 65535. ' +
      'Give a port from 1 to 65535.',
  )
  assert.match(refusal({ ports: [0] }), /live port 0/u)
  assert.match(refusal({ ports: [] }), /no list of ports/u)
  assert.match(refusal({ ports: [443, 443] }), /names one live port twice/u)
})

void test('AC-40: retries above the ceiling are refused with its sentence', () => {
  assert.equal(
    refusal({ retries: 6 }),
    'Connection desk in config/connections.ts has live.retries above 5 or below 0. ' +
      'Give a whole number from 0 to 5.',
  )
})

void test('AC-40: a bad answer size, header name or shape is refused with its sentence', () => {
  assert.match(refusal({ maxAnswer: 0 }), /live\.maxAnswer outside/u)
  assert.match(refusal({ idempotencyHeader: 'Bad Header' }), /no header name/u)
  assert.match(refusal('fast'), /live: that is no object/u)
})

void test('AC-28: no live key a connection declares turns on the same-machine switch', () => {
  for (const key of ['loopback', 'localhost', 'allowLoopback']) {
    assert.match(
      refusal({ [key]: true }),
      new RegExp(`has live\\.${key}, but live takes timeout`, 'u'),
    )
  }
})

void test('FR-13: a connection whose tools are not called live cannot declare a live policy', () => {
  const spec = { driver: 'http', hosts: ['api.shop.example'], live: { retries: 1 } }
  assert.throws(
    () => compileConnections([{ file, connection: 'shop', spec: spec }]),
    /only an openapi or connector package connection takes it/u,
  )
})
