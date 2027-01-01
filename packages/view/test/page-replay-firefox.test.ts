import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { replaysByClick, replaysByKey } from './story/replay-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser('firefox')
})

after(async () => {
  await browser.close()
})

void test('AC-45: in Firefox a click on Replay replays the story that ended', async () => {
  await replaysByClick(browser)
})

for (const key of ['Enter', 'Space'] as const) {
  void test(`AC-45: in Firefox Tab and ${key} replay the story that ended`, async () => {
    await replaysByKey(browser, key)
  })
}
