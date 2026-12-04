import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { dotLegs } from '../src/diagram/journey/dot/routes.js'
import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { linkPoints, shifted } from '../src/diagram/journey/rows-lines.js'
import { isRows, rowsLayout, type RowsGraph } from '../src/diagram/journey/rows.js'
import { spotOf } from '../src/diagram/journey/spot.js'
import { ENTRY, OUTPUT, type GraphNode, type PlanGraph } from '../src/diagram/plan-graph.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { planParts } from '../src/state/parts/plan-parts.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { refundEvents, refundPlan } from './events-support.js'

const plan = refundPlan()
const parts = planParts(plan)
const single = journeyGraph(planGraph(plan, new Set(['fraud'])))
const rows = rowsLayout(single, parts)

const nodeOf = (graph: PlanGraph, id: string): GraphNode => {
  const found = graph.nodes.find((node) => node.id === id)
  assert.ok(found !== undefined, id)
  return found
}

const middle = ({ y, height }: GraphNode): number => y + height / 2

const topLevel = (graph: RowsGraph): readonly GraphNode[] =>
  graph.nodes.filter(({ path }) => !path.includes('.'))

void test('AC-49: AC-51: the rows graph keeps the same nodes and edges by id, so routes, spot and camera read it', () => {
  assert.ok(isRows(rows))
  assert.equal(isRows(single), false)
  assert.deepEqual(
    rows.nodes.map(({ id }) => id),
    single.nodes.map(({ id }) => id),
  )
  assert.deepEqual(
    rows.edges.map(({ id }) => id),
    single.edges.map(({ id }) => id),
  )
  for (const node of rows.nodes) {
    const before = nodeOf(single, node.id)
    assert.deepEqual([node.width, node.height], [before.width, before.height])
  }
  assert.ok(rows.width < single.width, 'the rows are narrower than one long line')
  assert.ok(rows.height > single.height, 'the rows stack down')
})

void test('AC-49: one row per part, read left to right then down, entry first and output last', () => {
  assert.equal(rows.rows.length, parts.length)
  assert.deepEqual(
    rows.rows.map(({ name }) => name),
    parts.map(({ name }) => name),
  )
  const reading = [...topLevel(rows)].sort((one, other) =>
    middle(one) === middle(other) ? one.x - other.x : middle(one) - middle(other),
  )
  const expected = [
    ENTRY,
    ...new Set(parts.flatMap((part) => part.steps.map(({ path }) => path.split('.')[0]))),
    OUTPUT,
  ]
  assert.deepEqual(
    reading.map(({ id }) => id),
    expected,
  )
  for (const band of rows.rows) {
    const inside = topLevel(rows).filter(
      (node) => node.y >= band.y && node.y < band.y + band.height,
    )
    assert.ok(inside.length > 0, `part ${String(band.number)} holds a step`)
    assert.equal(new Set(inside.map(middle)).size, 1, 'one row shares one middle line')
  }
})

void test('AC-49: a Both at once box and a small agent move as one block with their inside', () => {
  for (const [outer, inner] of [
    ['lookups', 'lookups.order'],
    ['fraud', 'fraud.history'],
  ] as const) {
    const [was, wasIn] = [nodeOf(single, outer), nodeOf(single, inner)]
    const [now, nowIn] = [nodeOf(rows, outer), nodeOf(rows, inner)]
    assert.equal(nowIn.x - now.x, wasIn.x - was.x)
    assert.equal(nowIn.y - now.y, wasIn.y - was.y)
  }
})

void test('AC-51: a line wraps from the end of a row, under it, to the start of the next row', () => {
  const wrapped = rows.edges.filter(({ points }) => {
    const [first, last] = [points[0], points.at(-1)]
    return first !== undefined && last !== undefined && last.y > first.y && last.x < first.x
  })
  assert.equal(wrapped.length, rows.rows.length - 1)
  for (const edge of rows.edges) {
    const to = nodeOf(rows, edge.to)
    const last = edge.points.at(-1)
    assert.ok(last !== undefined)
    assert.ok(last.x >= to.x - 1 && last.x <= to.x + to.width + 1, `${edge.id} ends on ${edge.to}`)
  }
})

void test('AC-51: the dot legs and the spot read the rows graph as they read the single line', () => {
  const beats = buildStory(plan, refundEvents(), { pace: PACES.normal, reduced: true }).beats
  const legs = dotLegs(rows, beats, { rest: 21, completed: true })
  assert.equal(legs.length, beats.length)
  const run = reduceAll(refundEvents())
  assert.deepEqual([...spotOf(rows, { kind: 'enter', focus: 'entry' }, run).ids].sort(), [
    'customerNotes',
    'entry',
  ])
  assert.deepEqual([...spotOf(rows, { kind: 'finish', focus: 'end' }, run).ids].sort(), [
    'output',
    'refundIssued',
    'secondContact',
  ])
})

const code = (id: string): Step => ({ id, kind: 'code' })

void test('AC-49: a plan with no parts or an unknown block still gives one row with everything', () => {
  const bare = { plan: 1, agent: 'a', version: '1', steps: [code('a'), code('b')] }
  const graph = journeyGraph(planGraph(bare as unknown as Plan, new Set()))
  const none = rowsLayout(graph, [])
  assert.equal(none.rows.length, 1)
  assert.equal(none.nodes.length, graph.nodes.length)
  const empty = rowsLayout({ nodes: [], edges: [], width: 0, height: 0 }, [])
  assert.equal(empty.nodes.length, 0)
})

void test('AC-51: a line within a row runs straight or steps between middles, and moves with its block', () => {
  const box = (x: number, y: number): GraphNode => ({
    id: String(x),
    path: String(x),
    kind: 'step',
    x,
    y,
    width: 10,
    height: 10,
  })
  assert.deepEqual(linkPoints(box(0, 0), box(30, 0), { turn: 50, margin: 5 }), [
    { x: 10, y: 5 },
    { x: 30, y: 5 },
  ])
  assert.equal(linkPoints(box(0, 0), box(30, 4), { turn: 50, margin: 5 }).length, 4)
  assert.equal(linkPoints(box(30, 0), box(0, 60), { turn: 50, margin: 5 }).length, 6)
  assert.deepEqual(shifted([{ x: 1, y: 2 }], { dx: 3, dy: 4 }), [{ x: 4, y: 6 }])
  assert.deepEqual(shifted([{ x: 1, y: 2 }], undefined), [{ x: 1, y: 2 }])
})

void test('AC-51: a line to a node the graph does not hold keeps its own points', () => {
  const box = (id: string): GraphNode => ({
    id,
    path: id,
    kind: 'step',
    x: 0,
    y: 0,
    width: 10,
    height: 10,
  })
  const points = [
    { x: 1, y: 2 },
    { x: 3, y: 4 },
  ]
  const loose = {
    id: 'a->gone',
    kind: 'flow',
    from: 'a',
    to: 'gone',
    owner: '',
    lock: false,
    points,
  } as const
  const graph: PlanGraph = { nodes: [box('a')], edges: [loose], width: 10, height: 10 }
  const laid = rowsLayout(graph, [])
  assert.deepEqual(laid.edges[0]?.points, points)
  assert.notEqual(laid.nodes[0]?.x, 0, 'the node itself still moves into its row')
})
