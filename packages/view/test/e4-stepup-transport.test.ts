import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  boundAction,
  readStepUpMessage,
  STEP_UP_DONE,
  STEP_UP_MESSAGE,
  stepUpReturn,
  stepUpTransport,
} from '../src/data/stepup/step-up.js'
import { STEP_UP_WORDS } from '../src/state/stepup/stepup.js'

const ID = 'ef'.repeat(24)
const asked = JSON.stringify({
  code: 'step_up_required',
  challenge: { id: ID, url: '/console/step-up', expiresAt: 'x' },
})

const recording = (answers: Response[]) => {
  const sent: RequestInit[] = []
  const transport = (_url: string, init?: RequestInit): Promise<Response> => {
    sent.push(init ?? {})
    return Promise.resolve(answers.shift() ?? new Response(null, { status: 204 }))
  }
  return { sent, transport }
}

// @obligation AC-34
void test('AC-34: a guarded call asked to step up is sent again naming the challenge once confirmed', async () => {
  const { sent, transport } = recording([new Response(asked, { status: 401 })])
  const answer = await stepUpTransport(transport, () => Promise.resolve(true))('/api/x', {
    method: 'POST',
    body: '{"v":1}',
    headers: { 'content-type': 'application/json' },
  })
  assert.equal(answer.status, 204)
  assert.equal(sent.length, 2)
  const [, retry] = sent
  assert.deepEqual(retry?.headers, { 'content-type': 'application/json', 'Baori-Step-Up': ID })
  assert.equal(retry.body, '{"v":1}')
})

// @obligation AC-34
void test('AC-34: an unconfirmed step-up refuses the call and says nothing was done', async () => {
  const { sent, transport } = recording([new Response(asked, { status: 401 })])
  const answer = await stepUpTransport(transport, () => Promise.resolve(false))('/api/x')
  assert.equal(answer.status, 403)
  assert.deepEqual(await answer.json(), { error: STEP_UP_WORDS.cancelled })
  assert.equal(sent.length, 1)
})

void test('other answers pass through untouched', async () => {
  for (const first of [
    new Response('{}', { status: 200 }),
    new Response('{"error":"no key"}', { status: 401 }),
    new Response('not json', { status: 401 }),
  ]) {
    const { sent, transport } = recording([first])
    const answer = await stepUpTransport(transport, () => Promise.reject(new Error('asked')))(
      '/api/x',
    )
    assert.equal(answer, first)
    assert.equal(sent.length, 1)
  }
})

// @obligation AC-34
void test('AC-34: the returned page and its message name the challenge, from this origin only', () => {
  assert.deepEqual(stepUpReturn(STEP_UP_DONE, `?reconfirm=done&challenge=${ID}`), {
    challenge: ID,
    confirmed: true,
  })
  assert.deepEqual(stepUpReturn(STEP_UP_DONE, '?reconfirm=failed'), {
    challenge: '',
    confirmed: false,
  })
  assert.equal(stepUpReturn('/elsewhere', ''), undefined)
  const here = 'https://runtime.test'
  const awaited = { origin: here, here, challenge: ID }
  const good = { kind: STEP_UP_MESSAGE, challenge: ID, confirmed: true }
  assert.equal(readStepUpMessage(good, awaited), true)
  assert.equal(readStepUpMessage({ kind: STEP_UP_MESSAGE, confirmed: false }, awaited), false)
  assert.equal(readStepUpMessage(good, { ...awaited, origin: 'https://app.egret.test' }), undefined)
  assert.equal(readStepUpMessage({ ...good, challenge: 'other' }, awaited), undefined)
  assert.equal(readStepUpMessage({ kind: 'route' }, awaited), undefined)
  assert.equal(readStepUpMessage(null, awaited), undefined)
})

// @obligation AC-36
void test('AC-36: the prompt reads the exact bound action from the runtime, plainly when it cannot', async () => {
  const challenge = { id: ID, url: '/console/step-up', expiresAt: 'x' }
  const answering = (body: string) => () => Promise.resolve(new Response(body))
  assert.deepEqual(
    await boundAction(challenge, answering('{"kind":"secret","target":"STRIPE_KEY"}')),
    {
      kind: 'secret',
      target: 'STRIPE_KEY',
    },
  )
  assert.deepEqual(await boundAction(challenge, answering('{"kind":"rename","target":7}')), {
    kind: 'production-change',
    target: 'this action',
  })
  assert.deepEqual(await boundAction(challenge, answering('not json')), {
    kind: 'production-change',
    target: 'this action',
  })
  assert.deepEqual(await boundAction(challenge, () => Promise.reject(new Error('down'))), {
    kind: 'production-change',
    target: 'this action',
  })
})

void test('the bound action is read with the page fetch when no transport is given', async (t) => {
  t.mock.method(globalThis, 'fetch', () =>
    Promise.resolve(new Response('{"kind":"deploy","target":"release-9"}')),
  )
  const challenge = { id: ID, url: '/console/step-up', expiresAt: 'x' }
  assert.deepEqual(await boundAction(challenge), { kind: 'deploy', target: 'release-9' })
})
