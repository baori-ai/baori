import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { draftView } from '../src/state/draft/draft-status.js'
import { requireFreshBundle } from './bundle-support.js'
import { opened, plan } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const first = plan.steps.at(0)?.id ?? ''

// @obligation AC-39
void test('AC-39: the page reads the guard step test feed and its header counts the steps built and tested', async () => {
  const results = [{ step: first, passed: 1, failed: 0 }]
  const { header } = draftView(plan, results)
  assert.match(header, /^1 of \d+ steps built and tested$/u)
  const { page, done } = await opened(browser, { stepTests: results })
  try {
    await page.getByText(header, { exact: true }).waitFor()
    assert.ok((await page.getByText('draft', { exact: true }).count()) > 0)
  } finally {
    await done()
  }
})

// @obligation AC-39
void test('AC-39: with no step test feed the page shows no draft header and no draft word', async () => {
  const { page, done } = await opened(browser)
  try {
    await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
    assert.equal(await page.locator('[data-draft-header]').count(), 0)
    assert.equal(await page.getByText('draft', { exact: true }).count(), 0)
  } finally {
    await done()
  }
})
