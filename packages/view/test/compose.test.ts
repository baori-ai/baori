import assert from 'node:assert/strict'
import { test } from 'node:test'

import { absolute, composeShape, type Shape } from '../src/diagram/compose.js'
import { GAPS } from '../src/diagram/sizes.js'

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

void test('AC-53: a framed group holds its padding inside its box, so the next step keeps its gap', () => {
  const placed = composeShape({
    kind: 'chain',
    id: 'top',
    children: [
      { kind: 'lanes', id: 'group', framed: true, children: [leaf('a'), leaf('b')] },
      leaf('next'),
    ],
  })
  const group = at(placed.children, 0)
  const next = at(placed.children, 1)
  assert.equal(next.x - (group.x + group.width), GAPS.rank)
  const inner = at(group.children, 0)
  assert.equal(inner.x, GAPS.frame)
  assert.equal(inner.y >= GAPS.frame + GAPS.label, true)
  assert.equal(group.width, 100 + GAPS.frame * 2)
})

void test('AC-53: a framed chain keeps its inner line inside its padding', () => {
  const group = composeShape({
    kind: 'chain',
    id: 'group',
    framed: true,
    children: [leaf('a'), leaf('b')],
  })
  const point = at(at(group.edges, 0).points, 0)
  assert.ok(point.x >= at(group.children, 0).x + 100)
  assert.ok(point.y >= GAPS.frame + GAPS.label)
})
