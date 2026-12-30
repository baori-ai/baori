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
