import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { ENTRY, OUTPUT, type GraphNode } from '../src/diagram/plan-graph.js'
import { findStep } from '../src/diagram/plan-steps.js'
import { numberedSteps } from '../src/state/parts/plan-parts.js'
import type { Point } from '../src/diagram/layout.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { GAPS } from '../src/diagram/sizes.js'
import { refundPlan } from './events-support.js'

const plan = refundPlan()
const graph = planGraph(plan)
const nodeOf = (id: string, nodes: readonly GraphNode[] = graph.nodes): GraphNode => {
  const node = nodes.find((found) => found.id === id)
  if (node === undefined) throw new Error(`no node ${id}`)
  return node
}
const right = (node: GraphNode): number => node.x + node.width

const overlap = (a: GraphNode, b: GraphNode): boolean =>
  a.x < right(b) && b.x < right(a) && a.y < b.y + b.height && b.y < a.y + a.height

void test('AC-43: entry is left of every step and the output is rightmost', () => {
  const entry = nodeOf(ENTRY)
  const output = nodeOf(OUTPUT)
  for (const node of graph.nodes) {
    if (node.id !== ENTRY) assert.ok(entry.x < node.x, node.id)
    if (node.id !== OUTPUT) assert.ok(right(node) < right(output), node.id)
  }
})

void test('AC-43: steps run left to right in plan order', () => {
  const xs = plan.steps.map((step) => nodeOf(step.id).x)
  assert.deepEqual(
    xs,
    [...xs].sort((a, b) => a - b),
  )
})

void test('AC-43: tools and notifications sit in one right edge column past every step', () => {
  const ends = graph.nodes.filter((node) => node.kind === 'tool' || node.kind === 'channel')
  assert.deepEqual(ends.map(({ label }) => label).sort(), [
    'issue-refund',
    'lookup-customer',
    'lookup-order',
    'manual-refund',
    'recent-refunds',
    'slack',
  ])
  const steps = graph.nodes.filter(
    (node) => node.kind === 'step' || node.kind === 'lanes' || node.kind === 'frame',
  )
  const edge = Math.max(...steps.map(right))
  for (const end of ends) {
    assert.equal(end.x, ends[0]?.x)
    assert.ok(end.x > edge)
  }
})

void test('AC-43: lanes share a column with no overlap, inside one block', () => {
  const order = nodeOf('lookups.order')
  const customer = nodeOf('lookups.customer')
  const block = nodeOf('lookups')
  assert.equal(block.kind, 'lanes')
  assert.equal(order.x, customer.x)
  assert.equal(overlap(order, customer), false)
  assert.ok(block.x <= order.x && right(order) <= right(block))
})

void test('AC-43: no two top level nodes overlap', () => {
  const top = graph.nodes.filter((node) => !node.id.includes('.'))
  for (const a of top) {
    for (const b of top) assert.ok(a === b || !overlap(a, b), `${a.id} ${b.id}`)
  }
})

void test('AC-43: every edge into a tool has a lock and no other edge does', () => {
  for (const edge of graph.edges) {
    assert.equal(edge.lock, edge.to.startsWith('tool:'), edge.id)
  }
  const tools = graph.edges.filter((edge) => edge.kind === 'tool')
  assert.ok(tools.some((edge) => edge.owner === 'refund'))
  assert.ok(tools.some((edge) => edge.owner === 'refund.manualRefund'))
})

void test('AC-43: a sub-agent is one node, and expands in place with its own steps', () => {
  const closed = nodeOf('fraud')
  assert.equal(closed.kind, 'step')
  assert.equal(closed.collapsed, true)
  assert.equal(
    graph.nodes.some((node) => node.id === 'fraud.history'),
    false,
  )
  const open = planGraph(plan, new Set(['fraud']))
  const frame = nodeOf('fraud', open.nodes)
  assert.equal(frame.kind, 'frame')
  assert.equal(frame.collapsed, false)
  const inner = nodeOf('fraud.history', open.nodes)
  assert.ok(frame.x <= inner.x && right(inner) <= right(frame))
  assert.ok(frame.width > closed.width)
  assert.ok(open.edges.some((edge) => edge.from === 'fraud.history' && edge.to === 'fraud.verdict'))
  assert.equal(nodeOf('unlessType', open.nodes).x, nodeOf('unlessType').x)
})

void test('AC-43: a tool inside a closed sub-agent draws from the frame, inside an open one from its step', () => {
  const closed = graph.edges.find((edge) => edge.owner === 'fraud.history')
  assert.equal(closed?.from, 'fraud')
  const open = planGraph(plan, new Set(['fraud']))
  assert.equal(open.edges.find((edge) => edge.owner === 'fraud.history')?.from, 'fraud.history')
})

const small = (steps: Step[]): Plan => ({ ...plan, title: undefined, steps }) as unknown as Plan

void test('AC-43: every grouping kind draws, and a plan with no title names its agent', () => {
  const inner = { id: 'x', kind: 'code', step: 'x' } as unknown as Step
  const drawn = planGraph(
    small([
      { id: 'seq', kind: 'sequence', steps: [inner, { ...inner, id: 'y' }] } as unknown as Step,
      { id: 'par', kind: 'parallel', steps: [inner] } as unknown as Step,
      { id: 'all', kind: 'each', steps: [inner] } as unknown as Step,
      { id: 'wait', kind: 'wait', for: '1m' } as unknown as Step,
      { id: 'hold', kind: 'waitFor', event: 'e', source: 's' } as unknown as Step,
      { id: 'sub', kind: 'agent', agent: 'other', plan: { steps: [] } } as unknown as Step,
    ]),
    new Set(['sub']),
  )
  assert.equal(nodeOf('seq', drawn.nodes).kind, 'lanes')
  assert.equal(nodeOf('seq.y', drawn.nodes).kind, 'step')
  assert.equal(nodeOf('sub', drawn.nodes).kind, 'step')
  assert.equal(nodeOf(ENTRY, drawn.nodes).label, plan.agent)
})

void test('AC-43: a plan with no steps still draws entry to output', () => {
  const drawn = planGraph(small([]))
  assert.deepEqual(
    drawn.nodes.map(({ id }) => id),
    [ENTRY, OUTPUT],
  )
  assert.equal(drawn.edges.length, 1)
})

void test('FR-34 AC-50: the step counter total is the numbered steps, the one count the rail and stage use', () => {
  assert.equal(numberedSteps(plan.steps).length, 16)
})

void test('FR-32: a step is found by its path, inside a group, a sub-agent or as a fallback', () => {
  assert.equal(findStep(plan.steps, 'type')?.kind, 'ai')
  assert.equal(findStep(plan.steps, 'lookups.order')?.id, 'order')
  assert.equal(findStep(plan.steps, 'fraud.verdict')?.id, 'verdict')
  assert.equal(findStep(plan.steps, 'refund.manualRefund')?.id, 'manualRefund')
  assert.equal(findStep(plan.steps, 'nope'), undefined)
  assert.equal(findStep(plan.steps, 'type.nope'), undefined)
})

void test('FR-29: only the line into a write is marked as one', () => {
  const graph = planGraph(refundPlan())
  const lines = graph.edges.filter(({ kind }) => kind === 'tool')
  const written = lines.filter(({ write }) => write === true).map(({ to }) => to)
  assert.ok(written.includes('tool:issue-refund'))
  assert.ok(!written.includes('tool:lookup-order'))
})

const insideOf = (x: number, box: GraphNode): boolean => x > box.x && x < box.x + box.width

void test('AC-53: no line into a tool runs behind a step it does not leave from', () => {
  const graph = planGraph(refundPlan())
  const standing = graph.nodes.filter(({ kind }) => kind === 'step' || kind === 'lanes')
  for (const edge of graph.edges.filter(({ kind }) => kind !== 'flow')) {
    edge.points.slice(1, -1).forEach((point, at) => {
      const next = edge.points[at + 2]
      if (next?.x !== point.x) return
      const low = Math.min(point.y, next.y)
      const high = Math.max(point.y, next.y)
      for (const box of standing) {
        if (box.id === edge.from || edge.from.startsWith(`${box.id}.`)) continue
        const crosses = insideOf(point.x, box) && low < box.y + box.height && high > box.y
        assert.equal(crosses, false, `${edge.id} runs behind ${box.id}`)
      }
    })
  }
})

const crossesBox = (from: Point, to: Point, box: GraphNode): boolean =>
  Math.max(from.x, to.x) > box.x &&
  Math.min(from.x, to.x) < box.x + box.width &&
  Math.max(from.y, to.y) > box.y &&
  Math.min(from.y, to.y) < box.y + box.height

void test('AC-53: with a sub-agent expanded no line into a tool runs through its sibling', () => {
  const graph = planGraph(refundPlan(), new Set(['fraud']))
  const standing = graph.nodes.filter(({ kind }) => kind === 'step' || kind === 'lanes')
  const lines = graph.edges.filter(({ kind }) => kind !== 'flow')
  assert.ok(lines.some(({ from }) => from.startsWith('fraud.')))
  for (const { id, from, points } of lines) {
    points.slice(0, -1).forEach((point, at) => {
      const next = points[at + 1]
      assert.ok(next !== undefined)
      for (const box of standing) {
        if (box.id === from || from.startsWith(`${box.id}.`)) continue
        assert.equal(crossesBox(point, next, box), false, `${id} runs through ${box.id}`)
      }
    })
  }
})

void test('AC-53: the parallel block keeps its gap to the step after it', () => {
  const graph = planGraph(refundPlan())
  const lanes = graph.nodes.find(({ kind }) => kind === 'lanes')
  assert.ok(lanes !== undefined)
  const after = graph.nodes
    .filter(({ kind, x }) => kind === 'step' && x > lanes.x + lanes.width / 2)
    .filter(({ id }) => !id.startsWith(`${lanes.id}.`))
    .sort((a, b) => a.x - b.x)[0]
  assert.ok(after !== undefined)
  assert.ok(after.x - (lanes.x + lanes.width) >= GAPS.rank)
})
