import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { AXE_TAGS } from './walk-support.js'

const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice']

void test('RL-1642, AC-25: axe runs only the WCAG 2.0, 2.1 and 2.2 A and AA tags and best practice', () => {
  assert.deepEqual(AXE_TAGS, TAGS)
})

void test('AC-25: the RL-1642 rule script requires the same tags the walk runs', () => {
  const script = readFileSync(
    join(
      import.meta.dirname,
      '../../../.paqad/scripts/rules/react/accessibility/001-axe-runonly-tags.mjs',
    ),
    'utf8',
  )
  const listed = /const TAGS = \[([^\]]*)\]/u.exec(script)?.[1] ?? ''
  assert.deepEqual(
    listed.split(',').map((tag) => tag.trim().replace(/^'|'$/gu, '')),
    TAGS,
  )
})
