import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { listKeys } from '../src/state/lists/list-keys.js'

interface Mark {
  readonly start: number
  readonly focus: string
}

const markKey = (mark: Mark): string => `${String(mark.start)}/${mark.focus}`

const keyOf = (marks: readonly Mark[]): Map<Mark, string> => {
  const keys = listKeys(marks, markKey)
  return new Map(marks.map((mark, index) => [mark, keys[index] ?? '']))
}

const a: Mark = { start: 0, focus: 'lookup' }
const b: Mark = { start: 400, focus: 'refund' }
const c: Mark = { start: 900, focus: 'reply' }

void test('AC-22: a reordered list keeps each item on its own key', () => {
  const before = keyOf([a, b, c])
  const after = keyOf([c, a, b])
  for (const mark of [a, b, c]) assert.equal(after.get(mark), before.get(mark))
})

void test('AC-22: removing an item leaves every other key as it was', () => {
  const before = keyOf([a, b, c])
  const after = keyOf([a, c])
  assert.equal(after.get(a), before.get(a))
  assert.equal(after.get(c), before.get(c))
})

void test('AC-22: two marks at the same moment still take unique keys', () => {
  const twin: Mark = { start: 400, focus: 'refund' }
  const keys = listKeys([a, b, twin, c], markKey)
  assert.equal(new Set(keys).size, keys.length)
  assert.deepEqual(keys, ['0/lookup', '400/refund', '400/refund#2', '900/reply'])
})

void test('AC-22: Notebook, Bookshelf and TimelineMarks key their lists from the data, not the index', () => {
  const components = join(import.meta.dirname, '../src/components')
  for (const file of [
    'diagram/shelves/Notebook.tsx',
    'diagram/shelves/Bookshelf.tsx',
    'player/TimelineMarks.tsx',
  ]) {
    const source = readFileSync(join(components, file), 'utf8')
    assert.ok(source.includes('listKeys('), `${file} does not use listKeys`)
    assert.doesNotMatch(source, /key=\{`[^`]*String\(index\)/u, `${file} keys by the index`)
  }
})
