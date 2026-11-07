import assert from 'node:assert/strict'
import { test } from 'node:test'

import { absolute, composeShape, type Shape } from '../src/diagram/compose.js'

const at = <T>(list: readonly T[], index: number): T => {
  const found = list[index]
  if (found === undefined) throw new Error('nothing at that place')
  return found
}

const leaf = (id: string): Shape => ({ kind: 'leaf', id, width: 100, height: 50 })

void test('AC-43: a group is laid out first and composed as one sized box', () => {
  const box = composeShape({ kind: 'lanes', id: 'g', children: [leaf('a'), leaf('b')] })
  assert.equal(box.children.length, 2)
  assert.equal(box.width, 100)
  assert.ok(box.height >= 100)
  assert.equal(box.children[0]?.x, box.children[1]?.x)
  assert.deepEqual(box.edges, [])
})

void test('AC-43: a chain inside a chain nests, and its edges take the absolute place', () => {
  const placed = absolute(
    composeShape({
      kind: 'chain',
      id: 'top',
      children: [leaf('a'), { kind: 'chain', id: 'inner', children: [leaf('b'), leaf('c')] }],
    }),
    10,
    20,
  )
  assert.equal(placed.x, 10)
  assert.equal(placed.edges.length, 1)
  const inner = at(placed.children, 1)
  assert.equal(inner.edges.length, 1)
  const first = at(inner.children, 0)
  assert.ok(first.x >= inner.x)
  const point = at(at(inner.edges, 0).points, 0)
  assert.ok(point.x > inner.x)
})

void test('AC-43: a chain of one has no line, and absolute takes no shift by default', () => {
  const placed = absolute(composeShape({ kind: 'chain', id: 'top', children: [leaf('a')] }))
  assert.deepEqual(placed.edges, [])
  assert.equal(placed.x, 0)
  assert.equal(placed.y, 0)
})
