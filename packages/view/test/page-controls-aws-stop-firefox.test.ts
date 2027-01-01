import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { capacityHasItsOwnWords, readsOnlyTheControls } from './support/aws-stop-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser('firefox')
})

after(async () => {
  await browser.close()
})

void test('AC-91: a failed cap, an unreadable state and a failed restore each have their own sentence, in Firefox', async () => {
  await capacityHasItsOwnWords(browser)
})

void test('AC-91: while the stop lasts the page closes the run stream and reads only the controls, in Firefox', async () => {
  await readsOnlyTheControls(browser)
})
