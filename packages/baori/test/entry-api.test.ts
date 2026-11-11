import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { BuildError, entry } from '../src/index.js'
import { takeRecorded } from '../src/entries/recorder.js'
import { Base } from './__fixtures__/shop/base.js'

class Other extends Base {}

afterEach(() => {
  takeRecorded()
})

const shape = () =>
  takeRecorded().map(({ kind, path, agent, open }) => ({ kind, path, agent: agent.name, open }))

void test('AC-3: entry() registers several ways in on one line, in order', () => {
  entry(['http:/refunds', 'mcp', 'http'], Base)
  assert.deepEqual(shape(), [
    { kind: 'http', path: '/refunds', agent: 'Base', open: false },
    { kind: 'mcp', path: undefined, agent: 'Base', open: false },
    { kind: 'http', path: undefined, agent: 'Base', open: false },
  ])
})

void test('AC-3: entry.http and entry.mcp register one way each, and .public() marks it open', () => {
  entry.http('/order-status', Other).public()
  entry.mcp(Base)
  assert.deepEqual(shape(), [
    { kind: 'http', path: '/order-status', agent: 'Other', open: true },
    { kind: 'mcp', path: undefined, agent: 'Base', open: false },
  ])
})

void test('AC-9, AC-23: chat stops the build as later work, a webhook string names entry.webhook, a bad way names itself', () => {
  assert.throws(
    () => entry(['chat'], Base),
    (error: unknown) => error instanceof BuildError && error.code === 'entry-later-kind',
  )
  assert.throws(
    () => entry(['webhook:zendesk'], Base),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'entry-webhook-string' &&
      error.message.includes("entry.webhook('zendesk', Agent).signedWith('<connection>')"),
  )
  for (const way of ['ftp', 'http:refunds', 'http:/a b']) {
    assert.throws(
      () => entry([way], Base),
      (error: unknown) =>
        error instanceof BuildError &&
        error.code === 'entry-bad-way' &&
        error.message.includes(way),
    )
  }
})
