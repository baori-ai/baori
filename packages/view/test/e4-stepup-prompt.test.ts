import assert from 'node:assert/strict'
import { mkdirSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { restate, STEP_UP_WORDS, type BoundAction } from '../src/state/stepup/stepup.js'
import { openGuarded } from './e4/e4-support.js'
import { openBrowser } from './walk-support.js'

const shots = process.env.BAORI_STEPUP_SHOTS ?? join(tmpdir(), 'baori-stepup-shots')
let browser: Browser

before(async () => {
  mkdirSync(shots, { recursive: true })
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const ACTIONS: readonly BoundAction[] = [
  { kind: 'secret', target: 'STRIPE_KEY' },
  { kind: 'approver-change', target: 'refund' },
  { kind: 'high-risk-approval', target: 'refund 1042', amount: 'EUR 4,800' },
]

// @obligation AC-36
void test('AC-36: the high-risk prompt restates the exact bound action, screenshot', async () => {
  for (const action of ACTIONS) {
    const context = await browser.newContext({ viewport: { width: 480, height: 640 } })
    try {
      const { page } = await openGuarded(context, action)
      await page.getByRole('button', { name: 'Save STRIPE_KEY' }).click()
      const dialog = page.getByRole('dialog', { name: STEP_UP_WORDS.title })
      await dialog.waitFor()
      assert.equal(await dialog.locator('[data-step-up-action]').textContent(), restate(action))
      const path = join(shots, `stepup-${action.kind}.png`)
      await dialog.screenshot({ path })
      assert.ok(statSync(path).size > 0, `${action.kind} took no screenshot`)
    } finally {
      await context.close()
    }
  }
  assert.equal(
    restate(ACTIONS.at(-1) ?? { kind: 'secret', target: '' }),
    'Approve refund 1042 for EUR 4,800',
  )
})
