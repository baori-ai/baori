import assert from 'node:assert/strict'
import { test } from 'node:test'

import { AXE_TAGS } from './walk-support.js'

void test('RL-1642: axe runs only the WCAG 2.0, 2.1 and 2.2 A and AA tags and best practice', () => {
  assert.deepEqual(AXE_TAGS, ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa', 'best-practice'])
})
