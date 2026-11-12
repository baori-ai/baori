import assert from 'node:assert/strict'
import { test } from 'node:test'

import { render } from './draw-support.js'
import { Diagram } from '../src/components/diagram/Diagram.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import {
  OUTPUT,
  type GraphEdge,
  type GraphStub,
  type PlanGraph,
} from '../src/diagram/plan-graph.js'
import { GAPS } from '../src/diagram/sizes.js'
import { stagedGraph, stubLine } from '../src/diagram/stage/stubs.js'
import { emptyRun, type RunState } from '../src/state/run-state.js'
import { refundPlan } from './events-support.js'

const closed = planGraph(refundPlan())
const open = stagedGraph(closed)
const stubs = open.stubs ?? []
const stubNamed = (label: string, from: readonly GraphStub[] = stubs): GraphStub => {
  const found = from.find((stub) => stub.label === label)
  if (found === undefined) throw new Error(`no stub ${label}`)
  return found
}

void test('AC-55: every tool and channel of the refund plan has a stub, a lock only on tools', () => {
  const ends = closed.nodes.filter(({ kind }) => kind === 'tool' || kind === 'channel')
  const labels = [...new Set(stubs.map(({ label }) => label))].sort()
  assert.deepEqual(labels, ends.map(({ label }) => label).sort())
  for (const stub of stubs) assert.equal(stub.lock, stub.word === 'tool', stub.label)
  const slack = stubs.filter(({ label }) => label === 'slack').map(({ from }) => from)
  assert.deepEqual(slack.sort(), ['refundIssued', 'secondContact'])
})

void test('AC-55: with the panel open no line runs to the right edge, and nothing else moves', () => {
  assert.equal(
    open.nodes.some(({ kind }) => kind === 'tool' || kind === 'channel'),
    false,
  )
  assert.equal(
    open.edges.some(({ kind }) => kind !== 'flow'),
    false,
  )
  for (const node of open.nodes.filter(({ id }) => id !== OUTPUT)) {
    const same = closed.nodes.find(({ id }) => id === node.id)
    assert.deepEqual(node, same)
  }
})

interface Rect {
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

const apart = (a: Rect, b: Rect): boolean =>
  a.x >= b.x + b.width || a.x + a.width <= b.x || a.y >= b.y + b.height || a.y + a.height <= b.y

void test('AC-55: a stub stays short and under its step', () => {
  for (const stub of stubs) {
    const [start, , end] = stub.points
    assert.ok(start !== undefined && end !== undefined)
    assert.ok(end.y - start.y < 200, `${stub.label} drops too far`)
    assert.ok(end.x - start.x <= 32, `${stub.label} runs sideways`)
    const step = closed.nodes.find(({ id }) => id === stub.from)
    assert.ok(step !== undefined && start.y === step.y + step.height, stub.label)
    assert.ok(start.x > step.x && start.x < step.x + step.width, stub.label)
  }
})

void test('AC-55: a stub sits clear of every step and every other stub', () => {
  const boxes = open.nodes.filter(({ kind }) => kind === 'step' || kind === 'lanes')
  for (const stub of stubs) {
    for (const box of boxes) assert.ok(apart(stub.words, box), `${stub.label} on ${box.id}`)
    for (const other of stubs.filter((found) => found !== stub)) {
      assert.ok(apart(stub.words, other.words), `${stub.label} on ${other.label}`)
    }
  }
})

void test('AC-55: a parallel block hangs each lane tool under the block, one row each', () => {
  const order = stubNamed('lookup-order')
  const customer = stubNamed('lookup-customer')
  assert.equal(order.from, 'lookups')
  assert.equal(customer.from, 'lookups')
  assert.equal(order.points[0]?.x, customer.points[0]?.x)
  assert.notEqual(order.words.y, customer.words.y)
})

void test('AC-55: a fallback hangs under the step it stands in for', () => {
  assert.equal(stubNamed('manual-refund').from, 'refund')
  assert.equal(stubNamed('issue-refund').from, 'refund')
  assert.ok(stubNamed('issue-refund').words.y < stubNamed('manual-refund').words.y)
})

void test('AC-55: an open sub-agent hangs a tool under its inner step, a closed one under itself', () => {
  assert.equal(stubNamed('recent-refunds').from, 'fraud')
  const expanded = stagedGraph(planGraph(refundPlan(), new Set(['fraud'])))
  const inner = stubNamed('recent-refunds', expanded.stubs ?? [])
  assert.equal(inner.from, 'fraud.history')
  const frame = expanded.nodes.find(({ id }) => id === 'fraud')
  assert.ok(frame !== undefined && inner.words.y >= frame.y + frame.height)
})

void test('AC-55: the output moves in past the last step and the drawing narrows', () => {
  const output = open.nodes.find(({ id }) => id === OUTPUT)
  const line = open.edges.find(({ to }) => to === OUTPUT)
  assert.ok(output !== undefined && line !== undefined)
  assert.equal(line.points.at(-1)?.x, output.x)
  assert.ok(open.width < closed.width)
  assert.ok(open.height >= Math.max(...stubs.map(({ words }) => words.y + words.height)))
})

const line = (owner: string, more: Partial<GraphEdge> = {}): GraphEdge => ({
  id: `${owner}>tool:t`,
  kind: 'tool',
  from: owner,
  to: 'tool:t',
  owner,
  lock: true,
  points: [],
  ...more,
})
const tiny = (edges: readonly GraphEdge[]): PlanGraph => ({
  nodes: [
    { id: 'a', path: 'a', kind: 'step', x: 0, y: 0, width: 152, height: 96 },
    { id: 'a.b', path: 'a.b', kind: 'step', x: 0, y: 0, width: 152, height: 96 },
  ],
  edges,
  width: 152,
  height: 96,
})
const running = (status: string): RunState =>
  ({ ...emptyRun, steps: { 'a.b': { status } } }) as unknown as RunState

void test('AC-55: steps that call one tool gather into one stub, as far along as the furthest', () => {
  const [stub, ...none] = stagedGraph(tiny([line('a'), line('a.b', { from: 'a' })])).stubs ?? []
  assert.ok(stub !== undefined)
  assert.equal(none.length, 0)
  assert.equal(stubLine(stub, emptyRun, true), 'dashed')
  assert.equal(stubLine(stub, running('done'), true), 'solid')
  assert.equal(stubLine(stub, running('running'), true), 'flowing')
})

void test('AC-55: a refused write stays dashed in its stub, as a sent one goes solid', () => {
  const [stub] = stagedGraph(tiny([line('a.b', { from: 'a', write: true })])).stubs ?? []
  assert.ok(stub !== undefined)
  assert.equal(stubLine(stub, running('failed'), false), 'dashed')
  const sent = {
    ...emptyRun,
    steps: { 'a.b': { status: 'done', write: { state: 'sent' } } },
  } as unknown as RunState
  assert.equal(stubLine(stub, sent, false), 'solid')
})

void test('AC-55: a line from no drawn step has no stub', () => {
  assert.deepEqual(stagedGraph(tiny([line('ghost')])).stubs, [])
})

const drawn = (graph: PlanGraph, sentences?: ReadonlyMap<string, string>): string =>
  render(Diagram, {
    graph,
    run: emptyRun,
    live: false,
    sentences,
    onOpen: () => undefined,
    onExpand: () => undefined,
  })

void test('AC-55: the drawing shows the stubs with locks and names, and explain mode leaves them out', () => {
  const html = drawn(open)
  assert.ok(html.includes('data-stub="issue-refund"'))
  assert.ok(html.includes('data-edge="refund&gt;tool:issue-refund"'))
  assert.ok(html.includes('class="lock"'))
  assert.equal(drawn(open, new Map()).includes('data-stub'), false)
})

void test('AC-55: with the panel closed tools and channels stay on the right edge with no stubs', () => {
  const html = drawn(closed)
  assert.equal(closed.stubs, undefined)
  assert.equal(html.includes('data-stub'), false)
  assert.ok(html.includes('end-tool'))
})

void test('AC-51: a stub drops its natural gap, with no room added for a measure of height', () => {
  assert.equal(GAPS.stubDrop, 24)
})
