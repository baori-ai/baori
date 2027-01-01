import { before, test } from 'node:test'

import { webkit, type Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { fallbacksHold } from './story/fallback-text-support.js'
import { stepBoxesHold } from './story/step-box-support.js'
import { openBrowser } from './walk-support.js'

before(() => {
  requireFreshBundle()
})

const inBrowser = async (open: () => Promise<Browser>, hold = stepBoxesHold): Promise<void> => {
  const browser = await open()
  try {
    await hold(browser)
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

void test('AC-127: in Chrome the Fallback text is whole in its step box with the title, the status and the mark, live and saved', async () => {
  await inBrowser(() => openBrowser(), fallbacksHold)
})

void test('AC-127: in WebKit the Fallback text is whole in its step box with the title, the status and the mark, live and saved', async () => {
  await inBrowser(() => webkit.launch(), fallbacksHold)
})
