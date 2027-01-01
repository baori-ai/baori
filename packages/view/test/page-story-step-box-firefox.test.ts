import { test } from 'node:test'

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
