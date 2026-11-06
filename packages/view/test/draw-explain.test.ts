import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Diagram } from '../src/components/diagram/Diagram.js'
import { StepDetail } from '../src/components/panel/detail/StepDetail.js'
import { sentencesOf } from '../src/diagram/explain.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { findStep } from '../src/diagram/plan-steps.js'
import { NO_TITLE } from '../src/diagram/words.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun } from '../src/state/run-state.js'
import { planOfKinds, render } from './draw-support.js'
import { refundEvents, refundPlan, stepOf } from './events-support.js'

const noop = (): void => undefined
const props = { live: true, scale: 1, onOpen: noop, onExpand: noop }
const plan = refundPlan()

const visible = (markup: string): string =>
  markup.replace(/<title>[^<]*<\/title>/g, '').replace(/<[^>]*>/g, ' ')

const explained = (run = reduceAll(refundEvents())): string =>
  render(Diagram, { ...props, graph: planGraph(plan), run, sentences: sentencesOf(plan) })

void test('AC-34: every node shows its title from the plan and status words stay', () => {
  const text = visible(explained())
  assert.ok(text.includes('Classify the ticket'))
  assert.ok(text.includes('Issue the refund, 2 tries, or queue a manual refund'))
  assert.ok(text.includes('done'))
  assert.ok(text.includes('skipped'))
})

void test('AC-34: no lock, tool id, model, try count or prompt path is in the output', () => {
  const markup = explained()
  const text = visible(markup)
  assert.ok(!markup.includes('class="lock"'))
  assert.ok(!text.includes('issue-refund'))
  assert.ok(!text.includes('cheap'))
  assert.ok(!text.includes('prompts/'))
  assert.ok(!/\btry \d/.test(text))
  assert.ok(!text.includes('ai step'))
})

void test('AC-34: the approval keeps its condition, on every plan kind one row each', () => {
  assert.ok(visible(explained()).includes('when order total is over 100'))
  const kinds = planOfKinds()
  const markup = render(Diagram, {
    ...props,
    graph: planGraph(kinds),
    run: emptyRun,
    sentences: sentencesOf(kinds),
  })
  for (const title of [
    'A tool',
    'An ai step',
    'A gate',
    'An approval',
    'A parallel',
    'A sub-agent',
  ]) {
    assert.ok(visible(markup).includes(title), title)
  }
  assert.ok(visible(markup).includes('over 100 EUR'))
})

void test('FR-49: a step with no title shows the plain marker and no sentence is composed', () => {
  const steps = [{ id: 'bare', kind: 'code', step: 'x' }] as unknown as typeof plan.steps
  const bare = { ...plan, steps }
  const markup = render(Diagram, {
    ...props,
    graph: planGraph(bare),
    run: emptyRun,
    sentences: sentencesOf(bare),
  })
  assert.ok(visible(markup).includes(NO_TITLE))
})

void test('AC-34: a framed sub-agent and a lane block take their sentence too', () => {
  const graph = planGraph(plan, new Set(['fraud']))
  const markup = render(Diagram, { ...props, graph, run: emptyRun, sentences: sentencesOf(plan) })
  assert.ok(visible(markup).includes('Check for fraud'))
  assert.ok(visible(markup).includes('Look up the order and customer, if you can'))
})

void test('AC-34: the panel hides reads, tries, model and prompt path in explain mode', () => {
  const run = reduceAll(refundEvents())
  const markup = render(StepDetail, {
    plain: true,
    step: findStep(plan.steps, 'type') as never,
    state: stepOf(run, 'type') as never,
  })
  assert.ok(!markup.includes('cheap'))
  assert.ok(!markup.includes('Tries'))
  assert.ok(!markup.includes('Reads'))
})
