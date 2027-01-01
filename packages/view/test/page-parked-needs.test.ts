import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { ParkedCard } from '../src/components/panel/card/parked/ParkedCard.js'
import { settledOutput } from '../src/state/answer.js'
import { requireFreshBundle } from './bundle-support.js'
import { render } from './draw-support.js'
import { custom, stepRef } from './events-support.js'
import { heldRow, opened, started } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const parked = {
  runId: 'run_fake',
  step: 'refund',
  tool: 'issue-refund',
  operationId: 'op1',
  unknown: 'whether issue-refund took effect: it was sent and no answer came back',
  needs: ['amount', 'ok', 'reference'],
}
const refusal =
  "the settlement does not give the write's output: amount: expected number, got string"

void test('AC-36: the parked card shows one input per needed field and none when nothing is needed', () => {
  const markup = render(ParkedCard, { parked, onSettle: () => undefined })
  for (const field of parked.needs) assert.ok(markup.includes(`id="need-${field}"`))
  assert.equal(markup.split('<input').length - 1, 3)
  const bare = render(ParkedCard, { parked: { ...parked, needs: [] }, onSettle: () => undefined })
  assert.ok(!bare.includes('<input'))
})

void test('AC-36: a settled output reads numbers and yes or no, and keeps other text as typed', () => {
  assert.deepEqual(settledOutput({ amount: '120', ok: 'true', reference: 're_1', no: 'false' }), {
    amount: 120,
    ok: true,
    reference: 're_1',
    no: false,
  })
})

void test('AC-36: a person fills the needed fields, the settlement carries them, and a bad value shows the guard sentence', async () => {
  const replies = [{ status: 400, body: { error: refusal } }]
  const { page, guard, done } = await opened(browser, {
    runs: [{ ...heldRow, state: 'parked', pendingApprovals: 0 }],
    parked: [parked],
    events: [
      started(),
      custom(2, 'run.parked', {
        step: stepRef('refund'),
        operationId: 'op1',
        reason: 'unknown-write',
        sentence: 'no answer came back',
      }),
    ],
    onSettle: () => replies.shift() ?? { status: 200, body: {} },
  })
  try {
    await page.locator('[data-card="parked"]').waitFor()
    await page.getByLabel('What the write gave as amount', { exact: true }).fill('twelve')
    await page.getByLabel('What the write gave as ok', { exact: true }).fill('true')
    await page.getByLabel('What the write gave as reference', { exact: true }).fill('re_1')
    await page.getByRole('button', { name: /^It happened/ }).click()
    await page.locator('[data-refused]').waitFor()
    assert.equal(await page.locator('[data-refused]').textContent(), refusal)
    const posts = guard.posts.filter(({ url }) => url === '/api/parked/run_fake')
    assert.deepEqual(posts[0]?.body, {
      operationId: 'op1',
      happened: true,
      output: { amount: 'twelve', ok: true, reference: 're_1' },
      by: 'local developer',
    })
  } finally {
    await done()
  }
})

const euros = (amount: number) => ({ money: { amount, currency: 'EUR' } })
const budgetPark = custom(2, 'run.parked', {
  step: stepRef('refund'),
  reason: 'budget',
  sentence: 'the run has spent 2 EUR of its 2 EUR budget',
  envelope: 'run',
  field: 'money',
  runTotal: euros(2),
  budget: euros(2),
  most: euros(10),
  estimate: { cost: euros(1.8), itemsFinished: 10, itemsLeft: 90 },
})

void test('AC-69: on a budget park Tab goes from the limit over Raise, Finish and Stop, and a refusal is a status', async () => {
  const { page, guard, done } = await opened(browser, {
    runs: [{ ...heldRow, state: 'waiting', reason: 'budget', pendingApprovals: 0 }],
    events: [started(), budgetPark],
    onAnswer: () => ({ status: 409, body: { error: 'the run already moved on' } }),
  })
  try {
    const card = page.locator('[data-card="budget"]')
    await card.waitFor()
    await card.getByLabel('New run money limit').focus()
    const reached: string[] = []
    for (let press = 0; press < 3; press += 1) {
      await page.keyboard.press('Tab')
      reached.push(await page.evaluate(() => document.activeElement?.textContent ?? ''))
    }
    assert.deepEqual(reached, ['Raise the limit', 'Finish this step, then stop', 'Stop the run'])
    const finish = card.getByRole('button', { name: 'Finish this step, then stop' })
    for (const at of await card.locator('[data-budget]').all()) {
      const box = await at.boundingBox()
      assert.ok(box !== null && box.width >= 24 && box.height >= 24)
    }
    await finish.press('Enter')
    await card.getByRole('status').filter({ hasText: 'the run already moved on' }).waitFor()
    assert.deepEqual(
      guard.posts.filter(({ url }) => url.endsWith('/budget')).map(({ body }) => body),
      [{ finish: true, by: 'local developer' }],
    )
  } finally {
    await done()
  }
})

void test('AC-69: a run parked for another reason shows no Finish this step', async () => {
  const { page, done } = await opened(browser, {
    runs: [{ ...heldRow, state: 'parked', pendingApprovals: 0 }],
    parked: [parked],
    events: [
      started(),
      custom(2, 'run.parked', {
        step: stepRef('refund'),
        operationId: 'op1',
        reason: 'unknown-write',
        sentence: 'no answer came back',
      }),
    ],
  })
  try {
    await page.locator('[data-card="parked"]').waitFor()
    assert.equal(await page.getByRole('button', { name: /Finish this step/ }).count(), 0)
  } finally {
    await done()
  }
})
