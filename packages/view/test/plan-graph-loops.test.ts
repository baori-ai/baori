import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { Diagram } from '../src/components/diagram/Diagram.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { isLoop, itemCount } from '../src/diagram/plan-graph.js'
import { kindWord, loopWords } from '../src/diagram/words.js'
import { emptyRun, type RunState, type StepState } from '../src/state/run-state.js'
import { planOfKinds, render } from './draw-support.js'

const noop = (): void => undefined
const code = { id: 'inspect', kind: 'code', step: 'c', title: 'Inspect' } as unknown as Step
const each = { id: 'checked', kind: 'each', title: 'For each of lines', steps: [code] } as Step
const reduce = { id: 'total', kind: 'reduce', title: 'Go through lines', steps: [code] } as Step

const ran = (...paths: string[]): RunState => ({
  ...emptyRun,
  steps: Object.fromEntries(
    paths.map((path) => [path, { path, status: 'done' } as unknown as StepState]),
  ),
})

void test('AC-19: the loop shapes read in the words of the design', () => {
  assert.equal(kindWord('each'), 'for each')
  assert.equal(kindWord('reduce'), 'go through, carrying something along')
  assert.equal(loopWords('each', 1), 'for each, 1 item')
  assert.equal(loopWords('reduce', 3), 'go through, carrying something along, 3 items')
  assert.equal(isLoop(each), true)
  assert.equal(isLoop(code), false)
  assert.equal(isLoop(undefined), false)
})

void test('AC-19: a loop counts the items the run reached, once each, and nothing of another loop', () => {
  const paths = [
    'checked',
    'checked/a.inspect',
    'checked/a.more',
    'checked/b%2Ec.inspect',
    'checkedOther/x.y',
    'checked/z',
  ]
  assert.equal(itemCount('checked', paths), 3)
  assert.equal(itemCount('total', paths), 0)
})

void test('AC-19: the living view draws an each and a reduce as groups with their item count', () => {
  const graph = planGraph({ ...planOfKinds(), steps: [each, reduce] })
  const run = ran('checked', 'checked/a.inspect', 'checked/b.inspect', 'total/0.inspect')
  const markup = render(Diagram, { live: true, onOpen: noop, onExpand: noop, graph, run })
  assert.ok(markup.includes('for each, 2 items'))
  assert.ok(markup.includes('go through, carrying something along, 1 item'))
  assert.equal(graph.nodes.find((node) => node.id === 'checked')?.kind, 'lanes')
  assert.equal(graph.nodes.find((node) => node.id === 'total')?.kind, 'lanes')
})
