import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { recorded } from './events-support.js'
import { clocked, heldRow } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

void test('AC-21: a normal load and replay of the living view prints no error and reports none', async () => {
  const { page, done } = await clocked(browser, {
    runs: [heldRow],
    events: recorded('events-untrusted.jsonl'),
  })
  const heard: string[] = []
  page.on('pageerror', (error) => heard.push(error.message))
  page.on('console', (message) => {
    if (['error', 'warning'].includes(message.type())) heard.push(message.text())
  })
  try {
    await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
    await page.clock.runFor(1500)
    assert.deepEqual(heard, [])
  } finally {
    await done()
  }
})
