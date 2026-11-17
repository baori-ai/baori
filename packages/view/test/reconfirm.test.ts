import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createApi, GuardRefusal, signInAsked } from '../src/data/api.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { reduceView } from '../src/state/reduce-view.js'
import { emptyView } from '../src/state/view-state.js'
import {
  answeredWhen,
  askedPhase,
  offersSignIn,
  RECONFIRM_WORDS,
  returnedFrom,
  signInAddress,
  SIGN_IN_AGAIN,
  withoutReturned,
} from '../src/state/reconfirm/reconfirm.js'
import { asked, started } from './page-support.js'
import { custom } from './events-support.js'

void test('AC-31: each re-confirmation state says the answer was not sent, or asks for the answer again', () => {
  assert.match(RECONFIRM_WORDS.asked, /sign in again.*not sent.*still open/su)
  assert.match(RECONFIRM_WORDS.expired, /too old.*not sent.*still open/su)
  assert.match(RECONFIRM_WORDS.waiting, /^Waiting for sign-in/u)
  assert.equal(RECONFIRM_WORDS.cancelled, 'Answer not sent. The approval is still open.')
  assert.match(RECONFIRM_WORDS.failed, /did not finish.*not sent.*still open/su)
  assert.match(RECONFIRM_WORDS.done, /approve or decline again: nothing you chose before was sent/u)
  assert.equal(askedPhase(undefined), 'asked')
  assert.equal(askedPhase('failed'), 'asked')
  assert.equal(askedPhase('done'), 'expired')
  for (const phase of ['asked', 'expired', 'failed', 'cancelled'] as const)
    assert.equal(offersSignIn(phase), true)
  for (const phase of ['waiting', 'done'] as const) assert.equal(offersSignIn(phase), false)
})

void test('AC-30: a fresh sign-in returns to the same run, and the word it brings is read once', () => {
  assert.equal(
    signInAddress(SIGN_IN_AGAIN, 'run 1'),
    '/console/sign-in/start?fresh=1&return=%2F%3Frun%3Drun%25201',
  )
  assert.equal(signInAddress('/start', undefined), '/start?return=%2F')
  assert.equal(signInAddress(undefined, 'r'), `${SIGN_IN_AGAIN}&return=%2F%3Frun%3Dr`)
  assert.equal(returnedFrom('?run=r&reconfirm=done'), 'done')
  assert.equal(returnedFrom('?reconfirm=failed'), 'failed')
  assert.equal(returnedFrom('?reconfirm=other'), undefined)
  assert.equal(returnedFrom(''), undefined)
  assert.equal(withoutReturned('?run=r&reconfirm=done'), '?run=r')
  assert.equal(withoutReturned('?reconfirm=done'), '')
})

void test('AC-29: a refusal asking for a fresh sign-in keeps where to sign in, and a fresh answer forgets it', async () => {
  const api = createApi(() =>
    Promise.resolve(
      Response.json({ error: 'sign in again', signIn: SIGN_IN_AGAIN }, { status: 403 }),
    ),
  )
  const refusal = await api.answer('apr_1', { decision: 'approved', revision: 1, by: 'sara' }).then(
    () => undefined,
    (error: unknown) => error,
  )
  assert.equal(signInAsked(refusal), SIGN_IN_AGAIN)
  assert.equal(signInAsked(new GuardRefusal('no', 403)), undefined)
  assert.equal(signInAsked(new Error('down')), undefined)
  const refused = reduceView(emptyView, {
    type: 'answering',
    answering: false,
    refused: 'sign in again',
    signIn: SIGN_IN_AGAIN,
  })
  assert.equal(refused.signInAsked, SIGN_IN_AGAIN)
  assert.equal(reduceView(refused, { type: 'answering', answering: true }).signInAsked, undefined)
})

void test('AC-31: a signed-in answer shows who answered and when', () => {
  const run = reduceAll([
    started(),
    asked(2),
    custom(3, 'approval.answered', {
      approvalId: 'apr_1',
      decision: 'approved',
      by: 'sara',
      via: 'console',
      person: 'shop#00u1sara',
      signedInAt: 1793714400000,
      answeredAt: 1793714460000,
    }),
  ])
  const approval = run.approvals.largeRefund
  assert.equal(approval?.person, 'shop#00u1sara')
  assert.equal(approval.answeredAt, 1793714460000)
  assert.equal(answeredWhen(1793714460000), '2026-11-03 14:01 UTC')
})
