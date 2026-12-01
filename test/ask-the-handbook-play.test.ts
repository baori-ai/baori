import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ask, customOf, endOf, stepOf } from './plays/ask-the-handbook.js'
import { expenses, leave, start, syncNow, unreadable } from './plays/ask-the-handbook-library.js'
import { playing } from './plays/ask-the-handbook-run.js'

const leaveQuestion = 'How many days of leave do I get?'
const nothing = 'What is the policy on bringing a dog to the office?'

/** The passages a run's search gave, as the handbook step output holds them. */
const passagesOf = (seen: Parameters<typeof endOf>[0]): { address: string; document: string }[] =>
  (stepOf(seen, 'handbook')?.output ?? []) as { address: string; document: string }[]

// @obligation AC-19
void test('H1 answers from the leave policy and names it', () =>
  playing(
    async ({ dev }) => {
      assert.equal(syncNow(dev).status, 0)
      const seen = await ask(dev, leaveQuestion)
      const end = endOf(seen)
      assert.equal(end.outcome, 'completed')
      const result = end.result as { answer: string; source: string }
      assert.equal(result.source, 'Leave policy')
      assert.match(result.answer, /25 days/u)
      assert.equal(stepOf(seen, 'told')?.status, 'skipped')
    },
    { sample: true },
  ))

// @obligation AC-20
void test('H2 hands the question to the team contact', () =>
  playing(
    async ({ dev }) => {
      assert.equal(syncNow(dev).status, 0)
      const seen = await ask(dev, nothing)
      assert.deepEqual(passagesOf(seen), [])
      const told = String(stepOf(seen, 'told')?.output)
      assert.match(told, /went to the people team \(sam@example\.com\)/u)
      assert.match(String(customOf(seen, 'notify.sent')?.preview), /No handbook document covers/u)
      assert.deepEqual(customOf(seen, 'gate.stopped')?.action, {
        action: 'handover',
        to: 'people-team',
      })
      assert.equal(stepOf(seen, 'answer'), undefined, 'no answer is invented')
      assert.equal(endOf(seen).outcome, 'stopped')
    },
    { sample: true },
  ))

// @obligation AC-21
void test('H3 a changed document gives the new answer', () =>
  playing(async ({ dev, change }) => {
    assert.equal(syncNow(dev).status, 0)
    const first = await ask(dev, leaveQuestion)
    assert.match((endOf(first).result as { answer: string }).answer, /25 days/u)
    change({ 'item-leave': { ...leave, text: leave.text.replace('25 days', '30 days') } })
    const synced = syncNow(dev)
    assert.equal(synced.status, 0, synced.text)
    assert.match(synced.text, /1 changed/u)
    const again = await ask(dev, leaveQuestion)
    const result = endOf(again).result as { answer: string; source: string }
    assert.match(result.answer, /30 days/u)
    assert.doesNotMatch(result.answer, /25 days/u)
    assert.equal(result.source, 'Leave policy')
    assert.equal(
      passagesOf(again).filter((one) => one.address.startsWith('Leave policy')).length,
      1,
    )
  }))

// @obligation AC-22
void test('H4 a removed document withdraws the answer', () =>
  playing(async ({ dev, change }) => {
    assert.equal(syncNow(dev).status, 0)
    assert.equal(endOf(await ask(dev, leaveQuestion)).outcome, 'completed')
    change({ 'item-expenses': expenses })
    const synced = syncNow(dev)
    assert.equal(synced.status, 0, synced.text)
    assert.match(synced.text, /1 deleted/u)
    const again = await ask(dev, leaveQuestion)
    assert.equal(endOf(again).outcome, 'stopped')
    assert.equal(customOf(again, 'gate.stopped')?.action !== undefined, true)
    assert.equal(stepOf(again, 'answer'), undefined)
  }))

// @obligation AC-23
void test('H5 unsupported files are counted not read', () =>
  playing(
    ({ dev }) => {
      const synced = syncNow(dev)
      assert.equal(synced.status, 0, synced.text)
      assert.match(synced.text, /Not read: rota\.docx/u)
      assert.match(synced.text, /Not read: supplier\.pdf/u)
      return Promise.resolve()
    },
    { library: { ...start, ...unreadable } },
  ))
