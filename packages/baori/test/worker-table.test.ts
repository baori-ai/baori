import assert from 'node:assert/strict'
import { test } from 'node:test'

import { CallTable } from '../src/worker/call-table.js'
import { isLocalHost, isLocalHostHeader, urlHost } from '../src/worker/local-host.js'

void test('a reply reaches the call its id names, whatever the order', async () => {
  const table = new CallTable()
  const first = table.open()
  const second = table.open()
  table.settle({ id: second.id, answer: { n: 2 } })
  table.settle({ id: first.id, answer: { n: 1 } })
  assert.deepEqual(await first.settled, { kind: 'answer', fields: { n: 1 } })
  assert.deepEqual(await second.settled, { kind: 'answer', fields: { n: 2 } })
})

void test('AC-11: a reply naming no open call is ignored', async () => {
  const table = new CallTable()
  const call = table.open()
  for (const stray of [{ id: 999, answer: {} }, { answer: {} }, 'text', null, { id: 'one' }]) {
    table.settle(stray)
  }
  table.settle({ id: call.id, answer: { kept: true } })
  assert.deepEqual(await call.settled, { kind: 'answer', fields: { kept: true } })
})

const malformed: readonly [string, object][] = [
  ['an answer that is no object', { answer: 'text' }],
  ['an answer that is a list', { answer: [] }],
  ['a stated failure with no message', { stated: { retryable: true } }],
  ['a stated failure with no retryable', { stated: { message: 'm' } }],
  ['two answers at once', { answer: {}, stated: { message: 'm', retryable: true } }],
  ['nothing at all', {}],
]

for (const [name, envelope] of malformed) {
  void test(`AC-11: ${name} gives its call no usable answer`, async () => {
    const table = new CallTable()
    const call = table.open()
    table.settle({ id: call.id, ...envelope })
    assert.deepEqual(await call.settled, { kind: 'none' })
  })
}

void test('a whole stated failure is read as one', async () => {
  const table = new CallTable()
  const call = table.open()
  table.settle({ id: call.id, stated: { message: 'm', retryable: true } })
  assert.deepEqual(await call.settled, {
    kind: 'stated',
    failure: { message: 'm', retryable: true },
  })
})

void test('closing gives every waiting and later call no usable answer', async () => {
  const table = new CallTable()
  const waiting = table.open()
  table.closeAll()
  const later = table.open()
  assert.deepEqual(await waiting.settled, { kind: 'none' })
  assert.deepEqual(await later.settled, { kind: 'none' })
})

const hosts: readonly [string, boolean][] = [
  ['127.0.0.1', true],
  ['127.1.2.3', true],
  ['::1', true],
  ['::ffff:127.0.0.1', true],
  ['localhost', true],
  ['0.0.0.0', false],
  ['::', false],
  ['127.evil.example', false],
  ['localhost.evil.example', false],
  ['10.0.0.1', false],
  ['', false],
]

for (const [host, local] of hosts) {
  void test(`the host ${host === '' ? 'with no name' : host} ${local ? 'is' : 'is not'} local`, () => {
    assert.equal(isLocalHost(host), local)
  })
}

const headers: readonly [string | undefined, boolean][] = [
  ['127.0.0.1:4318', true],
  ['localhost:80', true],
  ['[::1]:4318', true],
  ['evil.example', false],
  ['127.0.0.1.evil.example:80', false],
  ['a b', false],
  [undefined, false],
]

for (const [header, local] of headers) {
  void test(`the Host header ${String(header)} ${local ? 'is' : 'is not'} local`, () => {
    assert.equal(isLocalHostHeader(header), local)
  })
}

void test('a URL brackets an address with colons', () => {
  assert.equal(urlHost('::1'), '[::1]')
  assert.equal(urlHost('127.0.0.1'), '127.0.0.1')
})
