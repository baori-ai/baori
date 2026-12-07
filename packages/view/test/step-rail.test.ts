import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { planParts } from '../src/state/parts/plan-parts.js'
import { ruleWords, shortSpan } from '../src/state/parts/rule-chips.js'
import { stepRail } from '../src/diagram/journey/step-rail.js'
import { ENTRY_ICON, OUTPUT_ICON, stepIcon } from '../src/diagram/journey/step-icons.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun } from '../src/state/run-state.js'
import { refundEvents, refundPlan } from './events-support.js'

const plan = refundPlan()
const parts = planParts(plan)
const done = reduceAll(refundEvents())
const total = parts.reduce((sum, part) => sum + part.steps.length, 0)

const stepNamed = (id: string): Step => {
  const found = parts.flatMap((part) => part.steps).find(({ path }) => path.endsWith(id))
  assert.ok(found !== undefined, id)
  return found.step
}

const wordsOf = (id: string): readonly string[] => ruleWords(stepNamed(id)).map(({ word }) => word)

void test('AC-53: the rail reads Step N of M · Part, its bar is named Step N of M, with an icon and facts', () => {
  const rail = stepRail(parts, 'type', done)
  assert.ok(rail !== undefined)
  assert.equal(rail.number, 3)
  assert.equal(rail.total, total)
  assert.equal(rail.label, `Step 3 of ${String(total)}`)
  assert.equal(rail.heading, `Step 3 of ${String(total)} · ${parts[0]?.name ?? ''}`)
  assert.equal(rail.icon, 'spark')
  assert.ok(rail.facts.length >= 2 && rail.facts.length <= 3)
  assert.deepEqual(rail.facts.slice(0, 2), ['AI · quick model', 'Done'])
})

void test('AC-53: a step inside a small agent or a Both at once box shows its numbered step', () => {
  assert.equal(stepRail(parts, 'fraud.history', done)?.icon, 'shield')
  const box = stepRail(parts, 'lookups', done)
  assert.ok(box !== undefined)
  assert.equal(box.icon, 'box')
  assert.deepEqual(box.facts, ['Looks up', 'Done', '3 tries'])
  assert.equal(stepRail(parts, 'refund', emptyRun)?.facts.at(1), 'Not reached yet')
  assert.equal(stepRail(parts, 'refund', done)?.icon, 'coin')
  assert.equal(stepRail(parts, 'wait', done)?.icon, 'clock')
  assert.equal(stepRail(parts, 'policies', done)?.icon, 'search')
})

void test('AC-53: the title, the start and the end are on no single step, so the rail says nothing', () => {
  for (const focus of ['all', 'entry', 'end']) assert.equal(stepRail(parts, focus, done), undefined)
  assert.equal(stepRail([], 'type', done), undefined)
})

void test('AC-52: AC-59: under each step its rules show as one or two words: 10 min, 2 days, tries, optional, backup, guarded', () => {
  assert.deepEqual(wordsOf('wait'), ['10 min'])
  assert.deepEqual(wordsOf('largeRefund'), ['2 days'])
  assert.deepEqual(wordsOf('order'), ['3 tries'])
  assert.deepEqual(wordsOf('customer'), ['3 tries', 'optional'])
  assert.deepEqual(wordsOf('refund'), ['2 tries', 'guarded', 'backup'])
  assert.deepEqual(wordsOf('reply'), ['backup'])
  assert.deepEqual(wordsOf('type'), [])
})

void test('AC-52: a span reads in short words, and a wait until, a wait for and untrusted have theirs', () => {
  assert.deepEqual(['10s', '1m', '1h', '3h', '1d', '2w', 'soon'].map(shortSpan), [
    '10 sec',
    '1 min',
    '1 hour',
    '3 hours',
    '1 day',
    '2 weeks',
    'soon',
  ])
  const step = (fields: object): Step => ({ id: 'x', kind: 'code', ...fields }) as unknown as Step
  assert.deepEqual(ruleWords(step({ kind: 'wait', until: 'Monday' })), [
    { icon: 'clock', word: 'until Monday' },
  ])
  assert.deepEqual(ruleWords(step({ kind: 'waitFor', within: '1d', event: 'x' })), [
    { icon: 'clock', word: '1 day' },
  ])
  assert.deepEqual(ruleWords(step({ untrusted: true })), [{ icon: 'alert', word: 'untrusted' }])
  assert.deepEqual(ruleWords(step({ kind: 'wait' })), [])
  assert.deepEqual(
    ruleWords(step({ kind: 'tool', access: 'write', idempotency: { supported: true } })),
    [{ icon: 'lock', word: 'guarded' }],
  )
})

void test('AC-71: every step kind maps to the mock icon set and its README reaction', () => {
  const kinds: readonly [Step, string, string][] = [
    [{ id: 'k', kind: 'knowledge' } as unknown as Step, 'search', 'scan'],
    [{ id: 'm', kind: 'memory', verb: 'recall' } as unknown as Step, 'book', 'pages'],
    [{ id: 'n', kind: 'memory', verb: 'remember' } as unknown as Step, 'book', 'notebook'],
    [{ id: 'a', kind: 'ai' } as unknown as Step, 'spark', 'pulse'],
    [{ id: 'g', kind: 'gate' } as unknown as Step, 'question', 'tick'],
    [{ id: 'r', kind: 'tool', access: 'read' } as unknown as Step, 'box', 'hop'],
    [{ id: 'w', kind: 'tool', access: 'write' } as unknown as Step, 'coin', 'flip'],
    [{ id: 'f', kind: 'agent' } as unknown as Step, 'shield', 'gauge'],
    [{ id: 'p', kind: 'approval' } as unknown as Step, 'user-check', 'ring'],
    [{ id: 't', kind: 'wait' } as unknown as Step, 'clock', 'dial'],
    [{ id: 'b', kind: 'notify' } as unknown as Step, 'bell', 'bell'],
    [{ id: 'u', kind: 'waitFor' } as unknown as Step, 'clock', 'dial'],
    [{ id: 'c', kind: 'code' } as unknown as Step, 'code', 'hop'],
    [{ id: 'e', kind: 'research' } as unknown as Step, 'box', 'hop'],
  ]
  for (const [step, icon, reaction] of kinds) {
    assert.deepEqual(stepIcon(step), { icon, reaction }, step.kind)
  }
  assert.deepEqual(ENTRY_ICON, { icon: 'mail', reaction: 'bounce' })
  assert.deepEqual(OUTPUT_ICON, { icon: 'flag', reaction: 'wave' })
})
