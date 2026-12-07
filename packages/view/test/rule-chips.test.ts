import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { ruleChips } from '../src/state/parts/rule-chips.js'

const words = (step: object): readonly string[] => ruleChips(step as Step).map(({ word }) => word)

void test('AC-45: rule words come from the step only, and a plain step has none', () => {
  assert.deepEqual(words({ id: 'a', kind: 'code' }), [])
  assert.deepEqual(words({ id: 'w', kind: 'wait', for: '10m' }), ['Waits 10m'])
  assert.deepEqual(words({ id: 'u', kind: 'wait', until: 'input.at' }), ['Waits until input.at'])
  assert.deepEqual(words({ id: 'e', kind: 'wait' }), [])
  assert.deepEqual(words({ id: 'f', kind: 'waitFor', event: 'reply', within: '2d' }), [
    'Waits up to 2d for reply',
  ])
  assert.deepEqual(words({ id: 'p', kind: 'approval', within: '2d' }), ['Answered within 2d'])
  assert.deepEqual(words({ id: 'q', kind: 'approval' }), [])
})

void test('AC-45: conditions, tries, guarded writes and marks each say one rule', () => {
  assert.deepEqual(
    words({ id: 'g', kind: 'gate', condition: { reads: [], label: 'unless it is clean' } }),
    ['Stops unless it is clean'],
  )
  assert.deepEqual(
    words({ id: 'n', kind: 'notify', condition: { reads: [], label: 'when vip' } }),
    ['Only when vip'],
  )
  assert.deepEqual(words({ id: 'n', kind: 'notify', condition: { reads: [] } }), [])
  assert.deepEqual(
    words({
      id: 't',
      kind: 'tool',
      access: 'write',
      retry: { tries: 2 },
      idempotency: { supported: true },
    }),
    ['2 tries', 'Sent at most once'],
  )
  assert.deepEqual(
    words({
      id: 'c',
      kind: 'tool',
      access: 'write',
      condition: { reads: ['x'], check: { read: 'x', op: '>', value: 1 } },
    }),
    ['The guard checks its condition before it runs'],
  )
  assert.deepEqual(words({ id: 'r', kind: 'tool', access: 'write' }), [])
  assert.deepEqual(words({ id: 'r', kind: 'tool', access: 'read', retry: {} }), [])
  assert.deepEqual(
    words({ id: 'o', kind: 'ai', optional: true, orUse: { id: 'b' }, untrusted: true }),
    [
      'Optional: goes on without it',
      'A backup step runs if it fails',
      'Its text is never followed as an order',
    ],
  )
})
