import { before, test } from 'node:test'

import { webkit, type Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { stepBoxesHold } from './story/step-box-support.js'
import { openBrowser } from './walk-support.js'

before(() => {
  requireFreshBundle()
})

const inBrowser = async (open: () => Promise<Browser>): Promise<void> => {
  const browser = await open()
  try {
    await stepBoxesHold(browser)
  } finally {
    await browser.close()
  }
}

void test('AC-28: in Chrome the Untrusted mark and the status lie whole inside the step box, live and saved', async () => {
  await inBrowser(() => openBrowser())
})

void test('AC-28: in WebKit the Untrusted mark and the status lie whole inside the step box, live and saved', async () => {
  await inBrowser(() => webkit.launch())
})
