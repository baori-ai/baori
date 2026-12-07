import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import {
  answerWords,
  NOT_A_NUMBER,
  parseTry,
  tryAnswer,
  tryIt,
  type TryIt,
} from '../src/state/policies/try-it.js'
import { refundPlan } from './events-support.js'

const approval = (id: string, check?: object, label?: string): object => ({
  id,
  kind: 'approval',
  approvers: [id],
  via: {},
  ...(check === undefined
    ? {}
    : { condition: { reads: [], ...(label === undefined ? {} : { label }), check } }),
})

const planOf = (...steps: object[]): Plan =>
  ({ plan: 1, agent: 'a', version: '1', steps }) as unknown as Plan

const box = (plan: Plan): TryIt => {
  const found = tryIt(plan)
  assert.ok(found !== undefined)
  return found
}

void test('AC-41: amount > 100 answers 100 and 99 alone and 101 with the named approvers', () => {
  const at = box(planOf(approval('lead', { read: 'amount', op: '>', value: 100 }, 'over 100')))
  assert.deepEqual(tryAnswer(at, 100), { alone: true })
  assert.deepEqual(tryAnswer(at, 99), { alone: true })
  const asks = tryAnswer(at, 101)
  assert.deepEqual(answerWords(asks), { head: 'Asks lead', line: 'over 100' })
  assert.deepEqual(answerWords(tryAnswer(at, 1)), {
    head: 'Goes on alone',
    line: 'No person is asked at this value.',
  })
  assert.deepEqual([at.min, at.max, at.start, at.read], [0, 200, 100, 'amount'])
})

void test('AC-41: the refund plan asks the lead over 100 and both over 1000, by its own checks', () => {
  const at = box(refundPlan())
  assert.deepEqual(answerWords(tryAnswer(at, 1001)), {
    head: 'Asks support-lead, finance',
    line: 'when order total is over 100; when order total is over 1000',
  })
})

void test('AC-41: every comparison is checked as the plan writes it', () => {
  const ops = (op: string, value: number, at: number): boolean =>
    !tryAnswer(box(planOf(approval('p', { read: 'x', op, value }))), at).alone
  assert.deepEqual(
    [ops('>=', 5, 5), ops('<', 5, 4), ops('<', 5, 5), ops('<=', 5, 5), ops('<=', 5, 6)],
    [true, true, false, true, false],
  )
  assert.deepEqual(
    answerWords(tryAnswer(box(planOf(approval('p', { read: 'x', op: '<', value: -3 }))), -9)),
    {
      head: 'Asks p',
      line: '',
    },
  )
  assert.equal(box(planOf(approval('p', { read: 'x', op: '<', value: -3 }))).max, 1)
  assert.equal(box(planOf(approval('p', { read: 'x', op: '<', value: -3 }))).min, -3)
})

void test('AC-41: approvals without a numeric check on one value give no Try it box', () => {
  assert.equal(tryIt(planOf({ id: 'c', kind: 'code' })), undefined)
  assert.equal(tryIt(planOf(approval('p'))), undefined)
  assert.equal(tryIt(planOf(approval('p', { read: 'x', op: '===', value: 5 }))), undefined)
  assert.equal(tryIt(planOf(approval('p', { read: 'x', op: '>', value: 'big' }))), undefined)
  assert.equal(
    tryIt(
      planOf(
        approval('p', { read: 'x', op: '>', value: 1 }),
        approval('q', { read: 'y', op: '>', value: 2 }),
      ),
    ),
    undefined,
  )
  assert.equal(
    tryIt(planOf(approval('p', { read: 'x', op: '>', value: 1 }), approval('q'))),
    undefined,
  )
})

void test('AC-42: a value that is not a number gives no answer and the plain hint', () => {
  assert.equal(parseTry('250'), 250)
  assert.equal(parseTry(' 12.5 '), 12.5)
  assert.equal(parseTry(''), undefined)
  assert.equal(parseTry('lots'), undefined)
  assert.equal(parseTry('Infinity'), undefined)
  assert.equal(NOT_A_NUMBER, 'Enter a number, like 250')
})
