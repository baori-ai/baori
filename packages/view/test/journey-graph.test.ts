import assert from 'node:assert/strict'
import { test } from 'node:test'

import { agentPaths, journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { OUTPUT } from '../src/diagram/plan-graph.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { GAPS } from '../src/diagram/sizes.js'
import { stagedGraph } from '../src/diagram/stage/stubs.js'
import { refundPlan } from './events-support.js'

const plan = refundPlan()
const full = planGraph(plan, new Set(['fraud']))
const journey = journeyGraph(full)

void test('AC-1: the story drawing has no tool or channel node and no tool or notify line', () => {
  assert.ok(full.nodes.some(({ kind }) => kind === 'tool' || kind === 'channel'))
  assert.equal(journey.nodes.filter(({ kind }) => kind === 'tool' || kind === 'channel').length, 0)
  assert.ok(journey.edges.every(({ kind }) => kind === 'flow'))
  assert.equal(journey.stubs, undefined)
})

void test('AC-1: the story drawing keeps every flow line and every step of the chain', () => {
  const flows = full.edges.filter(({ kind }) => kind === 'flow')
  assert.equal(journey.edges.length, flows.length)
  const steps = full.nodes.filter(({ kind }) => kind !== 'tool' && kind !== 'channel')
  assert.deepEqual(
    journey.nodes.map(({ id }) => id),
    steps.map(({ id }) => id),
  )
})

void test('AC-1: the output sits one column gap past the chain and its line ends on it', () => {
  const chain = journey.nodes.filter(({ id }) => id !== OUTPUT)
  const right = Math.max(...chain.map(({ x, width }) => x + width))
  const output = journey.nodes.find(({ id }) => id === OUTPUT)
  assert.ok(output !== undefined)
  assert.equal(output.x, right + GAPS.column)
  const line = journey.edges.find(({ to }) => to === OUTPUT)
  assert.equal(line?.points.at(-1)?.x, right + GAPS.column)
  assert.equal(journey.width, output.x + output.width)
})

void test('AC-1: a staged drawing with stubs also loses them in the story', () => {
  const staged = stagedGraph(full)
  assert.ok((staged.stubs ?? []).length > 0)
  assert.equal(journeyGraph(staged).stubs, undefined)
})

void test('a line with no points stays as it is when the output moves', () => {
  const bare = { ...full, edges: full.edges.map((edge) => ({ ...edge, points: [] })) }
  assert.ok(journeyGraph(bare).edges.every(({ points }) => points.length === 0))
})

void test('every sub-agent of a plan is named for the story to draw open, nested ones too', () => {
  assert.deepEqual(agentPaths(plan.steps), ['fraud'])
  const nested = { id: 'outer', kind: 'agent', plan: { steps: plan.steps } }
  const group = { id: 'group', kind: 'parallel', steps: [nested] }
  assert.deepEqual(agentPaths([group] as never), ['group.outer', 'group.outer.fraud'])
})
