import assert from 'node:assert/strict'
import { test } from 'node:test'

import { fullPageAddress, paneNeedsFullPage } from '../src/state/pane/bridge.js'
import {
  confirmAddress,
  readChallenge,
  refusedWords,
  restate,
  retryHeaders,
  STEP_UP_KINDS,
  warnAt,
  WARN_BEFORE_MS,
} from '../src/state/stepup/stepup.js'

const ID = 'cd'.repeat(24)
const asked = {
  code: 'step_up_required',
  challenge: { id: ID, url: '/console/step-up', expiresAt: 'x' },
}

// @obligation AC-36
void test('AC-36: every kind restates its exact target, an approval with its amount', () => {
  for (const kind of STEP_UP_KINDS) assert.ok(restate({ kind, target: 'T' }).endsWith(' T'), kind)
  assert.equal(restate({ kind: 'secret', target: 'STRIPE_KEY' }), 'Change the secret STRIPE_KEY')
  assert.equal(
    restate({ kind: 'high-risk-approval', target: 'refund 7', amount: 'EUR 10' }),
    'Approve refund 7 for EUR 10',
  )
})

// @obligation AC-34
void test('AC-34: only a well formed step_up_required answer is read, and the retry carries the id only', () => {
  const challenge = readChallenge(401, asked)
  assert.deepEqual(challenge, asked.challenge)
  assert.deepEqual(retryHeaders(asked.challenge), { 'Baori-Step-Up': ID })
  const refused = [
    [403, asked],
    [401, null],
    [401, { code: 'other', challenge: asked.challenge }],
    [401, { code: 'step_up_required', challenge: null }],
    [401, { code: 'step_up_required', challenge: { id: 1, url: '/', expiresAt: 'x' } }],
    [401, { code: 'step_up_required', challenge: { id: 'short', url: '/', expiresAt: 'x' } }],
    [
      401,
      { code: 'step_up_required', challenge: { id: ID, url: '//evil.example', expiresAt: 'x' } },
    ],
  ] as const
  for (const [status, body] of refused) assert.equal(readChallenge(status, body), undefined)
  assert.equal(
    confirmAddress(asked.challenge, '/console/secrets'),
    `/console/sign-in/start?challenge=${ID}&return=%2Fconsole%2Fsecrets`,
  )
  assert.match(refusedWords('challenge_expired'), /too long/)
  assert.match(refusedWords('confirmation_mismatch'), /different action/)
})

// @obligation AC-39
void test('AC-39: the idle warning comes two minutes before the idle sign-out, never in the past', () => {
  assert.equal(warnAt(60 * 60_000, 0), 60 * 60_000 - WARN_BEFORE_MS)
  assert.equal(warnAt(1000, 5000), 5000)
})

// @obligation AC-38
void test('AC-38: the pane falls back to the full page when cookies or passkeys are blocked', () => {
  assert.equal(paneNeedsFullPage({ cookies: true, passkeys: true }), false)
  assert.equal(paneNeedsFullPage({ cookies: false, passkeys: true }), true)
  assert.equal(paneNeedsFullPage({ cookies: true, passkeys: false }), true)
  assert.equal(fullPageAddress('/console/pane'), '/console/sign-in/start?return=%2Fconsole%2Fpane')
  assert.equal(fullPageAddress('https://evil.example/x'), '/console/sign-in/start?return=%2F')
})
