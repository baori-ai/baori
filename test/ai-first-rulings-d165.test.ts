import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const design = readFileSync(join(root, 'docs/design/ai-first.md'), 'utf8')

/** The text from a heading to the next heading of the same level. */
const section = (heading: string): string => {
  const start = design.indexOf(heading)
  assert.ok(start >= 0, `no section ${heading}`)
  const level = /^#+/.exec(heading)?.[0] ?? '##'
  const next = design.indexOf(`\n${level} `, start + heading.length)
  return next < 0 ? design.slice(start) : design.slice(start, next)
}

/** One numbered question of section 6, as its single line. */
const question = (open: string, n: number): string => {
  const line = new RegExp(`^${String(n)}\\. .*$`, 'm').exec(open)
  assert.ok(line, `no question ${String(n)}`)
  return line[0]
}

const RULINGS = ['AF-D165', 'AF-D166', 'AF-D167', 'AF-D168', 'AF-D169']
const ITEMS = ['### I5. ', '### I10. ', '### I11. ', '### I12. ', '### I30. ', '### I34. ']

// @obligation AC-1
void test('AC-1: section 5 holds one row for each of AF-D165 to AF-D169', () => {
  const decided = section('## 5. Decided')
  for (const ruling of RULINGS) {
    assert.match(decided, new RegExp(`^\\|.*\\| ${ruling} +\\|$`, 'm'), ruling)
  }
})

// @obligation AC-1
void test('AC-1: questions 6, 8, 21 and 22 are ruled and question 14 stays open', () => {
  const open = section('## 6. Open questions')
  const ruledBy: Record<number, string> = {
    6: 'AF-D168',
    8: 'AF-D166',
    21: 'AF-D165',
    22: 'AF-D169',
  }
  for (const [n, ruling] of Object.entries(ruledBy)) {
    assert.match(question(open, Number(n)), new RegExp(`Ruled 27 November 2026 \\(${ruling}`), n)
  }
  const fourteen = question(open, 14)
  assert.match(fourteen, /Still open \(2026-11-27\)/)
  assert.match(fourteen, /WebAuthn relying-party id/)
  assert.match(fourteen, /I27/)
})

// @obligation AC-1
void test('AC-1: I5, I10, I11, I12, I30 and I34 each carry a Ruled 27 November 2026 block', () => {
  for (const item of ITEMS) {
    assert.match(section(item), /^- \*\*Ruled 27 November 2026 \(AF-D165 to AF-D169; /m, item)
  }
})
