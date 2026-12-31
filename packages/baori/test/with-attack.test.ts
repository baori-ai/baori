import assert from 'node:assert/strict'
import { test } from 'node:test'

import { withAttack } from '../src/cli/test/guard-runners.js'

void test('AC-16: an attack rides in each text field that may hold it, and a field that may not stays as it is', () => {
  assert.deepEqual(withAttack({ order: 'a', size: 2 }, 'b'), { order: 'a\nb', size: 2 })
  const properties = {
    order: { type: 'string', maxLength: 3, format: 'date' },
    note: { type: 'string', maxLength: 2 },
    kind: { enum: ['a'] },
  }
  const input = { order: 'a', note: 'a', kind: 'a' }
  assert.deepEqual(withAttack(input, 'b', { type: 'object', properties }), {
    order: 'a\nb',
    note: 'a',
    kind: 'a',
  })
})
