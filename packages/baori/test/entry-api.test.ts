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

void test('AC-9: webhook and chat stop the build as later work, a bad way names itself', () => {
  for (const way of ['webhook:zendesk', 'chat']) {
    assert.throws(
      () => entry([way], Base),
      (error: unknown) => error instanceof BuildError && error.code === 'entry-later-kind',
    )
  }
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
