import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { Diagram } from '../src/components/diagram/Diagram.js'
import { LockMark } from '../src/components/diagram/LockMark.js'
import { StepNode } from '../src/components/diagram/node/StepNode.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { kindWords } from '../src/diagram/words.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun } from '../src/state/run-state.js'
import { kindRows, planOfKinds, render } from './draw-support.js'
import { refundEvents, refundPlan } from './events-support.js'

const noop = (): void => undefined
const props = { live: true, onOpen: noop, onExpand: noop }

void test('AC-44: every plan kind has a row here and a renderer that shows its title and a word', () => {
  assert.deepEqual(kindRows.map(({ kind }) => kind).sort(), Object.keys(kindWords).sort())
  const markup = render(Diagram, { ...props, graph: planGraph(planOfKinds()), run: emptyRun })
  for (const { id, title } of kindRows) {
    assert.ok(markup.includes(`data-step="${id}"`), id)
    assert.ok(markup.includes(String(title)), id)
  }
  assert.ok(markup.includes('not run'))
})

void test('RL-5931: a plan kind nobody knows shows a visible unknown marker', () => {
  const novel = { id: 'n', kind: 'novel', title: 'New' } as unknown as Step
  const graph = planGraph({ ...planOfKinds(), steps: [novel] })
  const markup = render(Diagram, { ...props, graph, run: emptyRun })
  assert.ok(markup.includes('unknown kind'))
})

void test('FR-31: each step is a real button named with its step name and state', () => {
  const graph = planGraph(refundPlan())
  const run = reduceAll(refundEvents())
  const markup = render(Diagram, { ...props, graph, run })
  assert.ok(markup.includes('<button type="button" class="node '))
  assert.match(markup, /data-step="type"[^>]*>.*?Classify the ticket.*?done/s)
  assert.ok(markup.includes('data-status="skipped"'))
})

void test('FR-29: a line shows its state, and a flowing one its pulse and still mark', () => {
  const graph = planGraph(refundPlan())
  const idle = render(Diagram, { ...props, graph, run: emptyRun })
  assert.ok(idle.includes('data-line="dashed"'))
  assert.ok(!idle.includes('class="pulse"'))
  const moving = reduceAll(refundEvents().slice(0, 2))
  const live = render(Diagram, { ...props, graph, run: moving })
  assert.ok(live.includes('data-line="flowing"'))
  assert.ok(live.includes('class="pulse"'))
  assert.ok(live.includes('class="pulse-still"'))
  const held = render(Diagram, { ...props, live: false, graph, run: moving })
  assert.ok(!held.includes('class="pulse"'))
})

void test('FR-30: an approval node shows its condition from the plan, and locks sit on tool edges', () => {
  const graph = planGraph(refundPlan())
  const markup = render(Diagram, { ...props, graph, run: emptyRun })
  assert.ok(markup.includes('when order total is over 100'))
  const edges = graph.edges.filter(({ lock }) => lock).length
  assert.equal(markup.split('class="lock"').length - 1, edges)
  assert.ok(render(LockMark, { at: { x: 1, y: 2 } }).includes('translate(1 2)'))
})

void test('FR-28: a sub-agent is framed, closed with a show button and open with a hide button', () => {
  const closed = render(Diagram, { ...props, graph: planGraph(refundPlan()), run: emptyRun })
  assert.ok(closed.includes('Show the steps of Check for fraud'))
  const open = planGraph(refundPlan(), new Set(['fraud']))
  const markup = render(Diagram, { ...props, graph: open, run: emptyRun, panel: 'fraud.history' })
  assert.ok(markup.includes('Hide the steps of Check for fraud'))
  assert.ok(markup.includes('class="frame-line"'))
  assert.ok(markup.includes('is-selected'))
})

void test('FR-32: an untrusted step and a held step are marked, and a graph node with no step draws nothing', () => {
  const graph = planGraph(planOfKinds())
  const markup = render(Diagram, { ...props, graph, run: emptyRun })
  assert.ok(markup.includes('is-untrusted'))
  assert.match(markup, /data-untrusted-mark="node"><svg[^]*?<\/svg>Untrusted</)
  const held = render(Diagram, {
    ...props,
    graph: planGraph(refundPlan()),
    run: reduceAll(refundEvents().slice(0, 35)),
  })
  assert.ok(held.includes('is-holding'))
  const node = { id: 'x', path: 'x', kind: 'step', x: 0, y: 0, width: 1, height: 1 } as const
  const bare = render(StepNode, { node, selected: false, holding: false, onOpen: noop })
  assert.equal(bare, '')
})
