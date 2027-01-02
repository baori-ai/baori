import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'
import { expect } from 'playwright/test'

import type { Event } from '@baori/contract'

import { shop } from '../../../test/cli-harness.js'
import { framework } from '../../../test/worker-harness.js'
import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { made, stepRef } from './events-support.js'
import { heldRow, pickRun } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const ORDERS = ['A-1001', 'A-1002', 'A-1003', 'A-1004', 'A-1005']
const PATHS = ['orders', 'checked', ...ORDERS.map((order) => `checked/${order}.returned`)]

const events: readonly Event[] = [
  made(1, { type: 'RUN_STARTED', threadId: 't' }),
  ...PATHS.flatMap((path, at) => [
    made(2 * at + 2, { type: 'STEP_STARTED', stepName: path, step: stepRef(path, 'code') }),
    made(2 * at + 3, {
      type: 'STEP_FINISHED',
      stepName: path,
      step: stepRef(path, 'code'),
      status: 'done',
    }),
  ]),
  made(20, { type: 'RUN_FINISHED', outcome: 'completed', result: { returned: 0 } }),
]

void test('AC-30: the living view draws the loop of the Nightly report over the orders, with its items', async () => {
  const { compileAgent } = await framework()
  const plan = await compileAgent({ root: shop, agent: 'nightly-report' })
  const run = {
    ...heldRow,
    id: 'run_nightly',
    agent: 'nightly-report',
    state: 'completed',
    pendingApprovals: 0,
  }
  const { page, done } = await openShell(browser, {
    hash: '#living-view',
    guard: { plan, runs: [run], approvals: [], events },
  })
  try {
    await pickRun(page, 'run_nightly')
    await page.getByRole('button', { name: 'Technical', exact: true }).click()
    const loop = page.locator('[data-step="checked"]')
    await expect(loop).toHaveText('For each of ordersfor each, 0 items, not run')
    await expect(page.locator('[data-step="checked.returned"]')).toContainText(
      'Say whether this order came back',
    )
    const story = page.getByRole('slider', { name: 'Story position' })
    await story.fill((await story.getAttribute('max')) ?? '')
    await expect(loop).toHaveText('For each of ordersfor each, 5 items, done')
  } finally {
    await done()
  }
})
