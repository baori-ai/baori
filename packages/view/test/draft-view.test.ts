import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as react from 'react'

import { draftLine, lineState } from '../src/diagram/edges.js'
import { OUTPUT, type GraphEdge, type GraphStub } from '../src/diagram/plan-graph.js'
import { draftPaths, draftView } from '../src/state/draft/draft-status.js'
import { emptyRun } from '../src/state/run-state.js'
import { render } from './draw-support.js'
import { refundPlan } from './events-support.js'

// The slice gate runs from the repo root, where tsx compiles JSX with the classic runtime, so React is global here.
Object.assign(globalThis, { React: react })
const { EdgeLine } = await import('../src/components/diagram/EdgeLine.js')
const { StubLine } = await import('../src/components/diagram/StubLine.js')

const points = [
  { x: 0, y: 0 },
  { x: 100, y: 0 },
]
const edge = (owner: string): GraphEdge => ({
  id: `e-${owner}`,
  kind: 'flow',
  from: 'a',
  to: owner,
  owner,
  lock: false,
  points,
})

// @obligation AC-38 PI-08
void test('AC-38: a project with no test results opens with every step draft and the header at 0 of N', () => {
  const plan = refundPlan()
  const view = draftView(plan, [])
  assert.equal(view.built, 0)
  assert.equal(view.header, `0 of ${String(view.total)} steps built and tested`)
  assert.ok(view.total > 0)
  assert.ok(Object.values(view.steps).every((one) => one.draft && one.word === 'draft'))
})

// @obligation AC-38 PI-08
void test('AC-38: building and testing one step turns exactly that step solid', () => {
  const plan = refundPlan()
  const first = plan.steps[0].id
  const view = draftView(plan, [{ step: first, passed: 2, failed: 0 }])
  assert.equal(view.built, 1)
  const solid = view.steps[first]
  assert.ok(solid)
  assert.equal(solid.draft, false)
  assert.equal(solid.word, 'built and tested')
  assert.equal(draftPaths(view).has(first), false)
  assert.equal(draftPaths(view).size, view.total - 1)
})

// @obligation AC-38 PI-08
void test('AC-38: a draft line has its own state and the word draft, and dashed keeps its meaning', () => {
  const draft = new Set(['s'])
  const of = (owner: string, set: ReadonlySet<string> | undefined) =>
    draftLine(edge(owner), set, lineState(edge(owner), emptyRun, true))
  assert.equal(of('s', draft), 'draft')
  assert.equal(of('s', undefined), 'dashed')
  assert.equal(of('t', draft), 'dashed')
  assert.equal(of(OUTPUT, new Set([OUTPUT])), 'dashed')
  const markup = render(EdgeLine, { edge: edge('s'), state: 'draft', marks: true })
  assert.match(markup, /line-draft/u)
  assert.match(markup, /<title>draft<\/title>/u)
  assert.ok(!render(EdgeLine, { edge: edge('s'), state: 'dashed', marks: true }).includes('draft'))
})

// @obligation AC-38 PI-08
void test('AC-38: a draft stub says the word draft as text', () => {
  const stub: GraphStub = {
    id: 'stub',
    kind: 'tool',
    from: 'a',
    label: 'orders',
    word: 'tool',
    lock: false,
    lines: [],
    points,
    end: { x: 100, y: 0 },
    words: { x: 0, y: 0, width: 50, height: 20 },
  }
  assert.match(render(StubLine, { stub, state: 'draft' }), /<span class="end-draft">draft<\/span>/u)
  assert.ok(!render(StubLine, { stub, state: 'dashed' }).includes('end-draft'))
})

// @obligation AC-39 PI-08
void test('AC-39: a step with failing tests stays draft and says why in plain words', () => {
  const plan = refundPlan()
  const name = plan.steps[0].id
  const one = draftView(plan, [{ step: name, passed: 3, failed: 1 }]).steps[name]
  assert.ok(one)
  assert.equal(one.draft, true)
  assert.match(one.why, /stays draft: 1 test fails\. Fix the step/u)
  assert.match(one.speech, /draft\. It stays draft/u)
  const two = draftView(plan, [{ step: name, passed: 0, failed: 2 }]).steps[name]
  assert.ok(two)
  assert.match(two.why, /2 tests fail/u)
})

// @obligation AC-39 PI-08
void test('AC-39: a step with no run or no passing test stays draft with its own reason', () => {
  const plan = refundPlan()
  const name = plan.steps[0].id
  const none = draftView(plan, []).steps[name]
  assert.ok(none)
  assert.match(none.why, /no test has run/u)
  const empty = draftView(plan, [{ step: name, passed: 0, failed: 0 }]).steps[name]
  assert.ok(empty)
  assert.match(empty.why, /no passing test/u)
})
