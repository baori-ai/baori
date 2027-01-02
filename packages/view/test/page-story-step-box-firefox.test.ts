import { test } from 'node:test'

import { fallbacksHold } from './story/fallback-text-support.js'
import { stepBoxesHold } from './story/step-box-support.js'
import { openBrowser } from './walk-support.js'

void test('AC-28: in Firefox the Untrusted mark and the status lie whole inside the step box, live and saved', async () => {
  const browser = await openBrowser('firefox')
  try {
    await stepBoxesHold(browser)
  } finally {
    await browser.close()
  }
})

void test('AC-127: in Firefox the Fallback text is whole in its step box with the title, the status and the mark, live and saved', async () => {
  const browser = await openBrowser('firefox')
  try {
    await fallbacksHold(browser)
  } finally {
    await browser.close()
  }
})
