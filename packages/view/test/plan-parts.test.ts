import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import {
  BOTH_AT_ONCE,
  cutRows,
  joinDecisions,
  numberedSteps,
  partName,
  partOfPath,
  planParts,
  ROW_CAP,
  type Part,
} from '../src/state/parts/plan-parts.js'
import { refundPlan } from './events-support.js'

const code = (id: string): Step => ({ id, kind: 'code' })
const gate = (id: string): Step => ({ id, kind: 'gate', condition: { reads: ['x'] } })
const both = (id: string, ...steps: Step[]): Step =>
  ({ id, kind: 'parallel', steps }) as unknown as Step
const write = (id: string): Step => ({ id, kind: 'tool', tool: id, access: 'write' })
const asks = (id: string): Step =>
  ({ id, kind: 'approval', approvers: ['lead'], via: {} }) as unknown as Step

const planOf = (...steps: Step[]): Plan =>
  ({ plan: 1, agent: 'a', version: '1', steps }) as unknown as Plan

const numbersOf = (parts: readonly Part[]): readonly (readonly number[])[] =>
  parts.map((part) => part.steps.map(({ number }) => number))

const everyStepOnce = (parts: readonly Part[], total: number): void => {
  assert.deepEqual(
    parts.flatMap((part) => part.steps.map(({ number }) => number)),
    Array.from({ length: total }, (_, at) => at + 1),
  )
}

void test('AC-49: a plan with no gate or approval is cut only at the row cap', () => {
  const parts = planParts(planOf(...Array.from({ length: 7 }, (_, at) => code(`s${String(at)}`))))
  assert.deepEqual(numbersOf(parts), [
    [1, 2, 3, 4, 5],
    [6, 7],
  ])
  everyStepOnce(parts, 7)
})

void test('AC-49: a row exactly at the cap stays one part, one over it starts the next', () => {
  const at = planParts(planOf(...Array.from({ length: ROW_CAP }, (_, n) => code(`s${String(n)}`))))
  assert.equal(at.length, 1)
  const over = planParts(
    planOf(...Array.from({ length: ROW_CAP + 1 }, (_, n) => code(`s${String(n)}`))),
  )
  assert.deepEqual(numbersOf(over), [[1, 2, 3, 4, 5], [6]])
})

void test('AC-49: a gate as the last step closes the last part with no empty part after it', () => {
  const parts = planParts(planOf(code('a'), code('b'), gate('g')))
  assert.deepEqual(numbersOf(parts), [[1, 2, 3]])
  assert.equal(parts[0]?.name, 'Understand')
})

void test('AC-49: a Both at once group that straddles the cap moves whole to the next part', () => {
  const plan = planOf(code('a'), code('b'), code('c'), code('d'), both('p', code('x'), code('y')))
  const parts = planParts(plan)
  assert.deepEqual(numbersOf(parts), [
    [1, 2, 3, 4],
    [5, 6],
  ])
  assert.equal(parts[1]?.slots[0]?.kind, 'both')
  assert.equal(BOTH_AT_ONCE, 'Both at once')
  everyStepOnce(parts, 6)
})

void test('AC-49: parts are cut after a gate or an approval and named from the fixed table', () => {
  const plan = planOf(
    code('a'),
    gate('g'),
    code('b'),
    asks('ok'),
    write('pay'),
    code('c'),
    code('d'),
  )
  const parts = planParts(plan)
  assert.deepEqual(numbersOf(parts), [
    [1, 2],
    [3, 4],
    [5, 6, 7],
  ])
  assert.deepEqual(
    parts.map(({ name }) => name),
    ['Understand', 'Decide', 'Close'],
  )
})

void test('AC-49: a part in the middle is named Act for writes and Check otherwise', () => {
  const steps = numberedSteps([write('w')])
  assert.equal(partName(1, 4, steps), 'Act')
  assert.equal(partName(1, 4, numberedSteps([code('c')])), 'Check')
  assert.equal(partName(3, 4, steps), 'Close')
})

void test('AC-49: a group that is not parallel gives its steps their own places', () => {
  const sequence = { id: 'seq', kind: 'sequence', steps: [code('x'), code('y')] } as unknown as Step
  const parts = planParts(planOf(code('a'), sequence))
  assert.deepEqual(
    parts[0]?.slots.map(({ kind, steps }) => [kind, steps.map(({ path }) => path)]),
    [
      ['one', ['a']],
      ['one', ['seq.x']],
      ['one', ['seq.y']],
    ],
  )
})

void test('AC-49: a cap smaller than a Both at once box still keeps every step once', () => {
  const rows = cutRows(
    planParts(planOf(both('p', code('x'), code('y')), code('z'))).flatMap(({ slots }) => slots),
    1,
  )
  assert.deepEqual(
    rows.map((row) => row.length),
    [1, 1],
  )
})

void test('AC-50: the refund plan numbers every step once, in reading order, by path', () => {
  const plan = refundPlan()
  const numbered = numberedSteps(plan.steps)
  const parts = planParts(plan)
  everyStepOnce(parts, numbered.length)
  const byPath = partOfPath(parts)
  assert.equal(byPath.size, numbered.length)
  assert.equal(byPath.get('lookups.order')?.slots.find(({ kind }) => kind === 'both')?.kind, 'both')
  assert.equal(parts[0]?.name, 'Understand')
  assert.equal(parts.at(-1)?.name, 'Close')
})

void test('AC-49: rows that only decide, one after another, join into one Decide row', () => {
  const plan = planOf(code('a'), gate('g'), asks('one'), asks('two'), write('pay'), code('z'))
  const parts = planParts(plan)
  assert.deepEqual(numbersOf(parts), [
    [1, 2],
    [3, 4],
    [5, 6],
  ])
  assert.deepEqual(
    parts.map(({ name }) => name),
    ['Understand', 'Decide', 'Close'],
  )
  everyStepOnce(parts, 6)
})

void test('AC-49: decision rows join only while they fit the cap, and a mixed row never joins', () => {
  const rows = cutRows(
    [asks('a'), asks('b'), asks('c'), code('d'), asks('e')].map((step, at) => ({
      kind: 'one' as const,
      steps: [{ number: at + 1, path: step.id, step }],
    })),
  )
  assert.deepEqual(
    joinDecisions(rows, 2).map((row) => row.length),
    [2, 1, 2],
  )
})

void test('AC-49: the refund plan reads in five rows, Understand, Check, Decide, Act, Close', () => {
  assert.deepEqual(
    planParts(refundPlan()).map(({ name }) => name),
    ['Understand', 'Check', 'Decide', 'Act', 'Close'],
  )
})
