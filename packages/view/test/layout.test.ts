import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { layoutGraph, pointsOf } from '../src/diagram/layout.js'
import { GRID } from '../src/diagram/sizes.js'
import { packageRoot } from './bundle-support.js'
import { tokenValue } from './tokens-support.js'

const node = (id: string, width = 100, height = 50) => ({ id, width, height })

void test('AC-41: dagre has one importer, and src/state uses no browser API or React', () => {
  const files = readdirSync(join(packageRoot, 'src'), { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && /\.tsx?$/.test(entry.name))
    .map((entry) => join(entry.parentPath, entry.name))
  const importers = files.filter((file) => readFileSync(file, 'utf8').includes('@dagrejs/dagre'))
  assert.deepEqual(importers, [join(packageRoot, 'src/diagram/layout.ts')])
  const state = files.filter((file) => file.includes('/src/state/'))
  assert.ok(state.length > 0)
  for (const file of state) {
    assert.doesNotMatch(
      readFileSync(file, 'utf8'),
      /from 'react|\b(window|document|localStorage|fetch|EventSource|navigator)\b/,
      file,
    )
  }
})

void test('AC-41: fetch and EventSource appear only under src/data', () => {
  const files = readdirSync(join(packageRoot, 'src'), { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && /\.tsx?$/.test(entry.name))
    .map((entry) => join(entry.parentPath, entry.name))
    .filter((file) => !file.includes('/src/data/'))
  for (const file of files) {
    assert.doesNotMatch(readFileSync(file, 'utf8'), /\bfetch\(|new EventSource/, file)
  }
})

void test('AC-43: the layout runs left to right and reports its size', () => {
  const laid = layoutGraph({
    nodes: [node('a'), node('b')],
    edges: [{ from: 'a', to: 'b' }],
    rankGap: 40,
    nodeGap: 16,
  })
  const [a, b] = laid.nodes
  assert.ok((a?.x ?? 0) + 100 <= (b?.x ?? 0))
  assert.equal(laid.width, 240)
  assert.ok((laid.edges[0]?.points.length ?? 0) >= 2)
})

void test('AC-43: unlinked nodes share a column with no overlap', () => {
  const laid = layoutGraph({
    nodes: [node('a'), node('b')],
    edges: [],
    rankGap: 40,
    nodeGap: 16,
  })
  const [a, b] = laid.nodes
  assert.equal(a?.x, b?.x)
  assert.ok(Math.abs((a?.y ?? 0) - (b?.y ?? 0)) >= 66)
})

void test('AC-43: the grid constant equals --space-8', () => {
  assert.equal(`${String(GRID / 16)}rem`, tokenValue('--space-8'))
})

void test('AC-19: the layout through dagre bundled types gives the same places and routes', () => {
  const box = { width: 40, height: 20 }
  const placed = layoutGraph({
    nodes: [
      { id: 'a', ...box },
      { id: 'b', ...box },
      { id: 'c', ...box },
    ],
    edges: [
      { from: 'a', to: 'b' },
      { from: 'a', to: 'c' },
    ],
    rankGap: 30,
    nodeGap: 10,
  })
  assert.deepEqual(
    placed.nodes.map(({ id, x, y }) => [id, x, y]),
    [
      ['a', 0, 15],
      ['b', 70, 30],
      ['c', 70, 0],
    ],
  )
  assert.deepEqual(
    placed.edges.map(({ points }) => points.map(({ x, y }) => [x, Math.round(y)])),
    [
      [
        [40, 34],
        [55, 40],
        [70, 40],
      ],
      [
        [40, 16],
        [55, 10],
        [70, 10],
      ],
    ],
  )
  assert.deepEqual([placed.width, placed.height], [110, 50])
})

void test('an edge dagre leaves without points is drawn with none, and one with points keeps them', () => {
  assert.deepEqual(pointsOf({}), [])
  assert.deepEqual(pointsOf({ points: [{ x: 1, y: 2 }] }), [{ x: 1, y: 2 }])
})
