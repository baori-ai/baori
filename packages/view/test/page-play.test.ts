import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { opened, startedRuns } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const playButton = (page: Page): Locator => page.getByRole('button', { name: 'Play', exact: true })

void test('AC-23: play pressed twice starts one run', async () => {
  const { page, guard, done } = await opened(browser)
  try {
    await playButton(page).waitFor()
    await playButton(page).evaluate((button: HTMLButtonElement) => {
      button.click()
      button.click()
    })
    await page.waitForFunction(() => document.querySelector('[data-empty="yes"]') === null)
    assert.equal(startedRuns(guard), 1)
  } finally {
    await done()
  }
})

void test('AC-23: escape with no panel open does nothing and space on no control plays', async () => {
  const { page, guard, done } = await opened(browser)
  try {
    await playButton(page).waitFor()
    await page.keyboard.press('Escape')
    assert.equal(startedRuns(guard), 0)
    assert.equal(await page.getByRole('complementary', { name: 'Step detail' }).count(), 0)
    await page.keyboard.press('Space')
    await page.waitForFunction(() => document.querySelector('[data-empty="yes"]') === null)
    assert.equal(startedRuns(guard), 1)
  } finally {
    await done()
  }
})

void test('AC-23: an agent with no sample stays on the drawing with one sentence and no post', async () => {
  const { page, guard, done } = await opened(browser, { samples: [] })
  try {
    await playButton(page).click()
    await page.locator('[data-notice]:not([data-controls] *)').waitFor()
    assert.match(
      (await page.locator('[data-notice]:not([data-controls] *)').textContent()) ?? '',
      /has no sample yet/,
    )
    assert.equal(startedRuns(guard), 0)
    assert.equal(await page.locator('[data-picker="yes"] option[data-run]').count(), 0)
    assert.equal(await playButton(page).isEnabled(), true)
  } finally {
    await done()
  }
})

void test('FR-11: Play uses the samples the guard holds now, though the plan digest stood still', async () => {
  const { page, guard, done } = await opened(browser, {
    samples: [{ id: 'OLD-T-3' }],
    onStart: () => ({ status: 400, body: { error: 'stop here' } }),
  })
  try {
    await page.locator('[data-empty="yes"]').waitFor()
    guard.set({ samples: [{ id: 'NEW-T-3' }] })
    await playButton(page).click()
    await page.locator('[data-notice]:not([data-controls] *)').waitFor()
    const sent = JSON.stringify(guard.posts.filter(({ url }) => url === '/api/runs'))
    assert.match(sent, /NEW-T-3/)
    assert.doesNotMatch(sent, /OLD-T-3/)
  } finally {
    await done()
  }
})

void test('AC-23: a sample the guard refuses shows its sentence with no rail row, and Play stays', async () => {
  const { page, done } = await opened(browser, {
    onStart: () => ({ status: 400, body: { error: 'the input does not match the schema: id' } }),
  })
  try {
    await playButton(page).click()
    await page.locator('[data-notice]:not([data-controls] *)').waitFor()
    assert.match(
      (await page.locator('[data-notice]:not([data-controls] *)').textContent()) ?? '',
      /does not match the schema/,
    )
    assert.equal(await page.locator('[data-picker="yes"] option[data-run]').count(), 0)
    assert.equal(await playButton(page).isEnabled(), true)
  } finally {
    await done()
  }
})

void test('AC-37: a guard reporting allowRemote shows the sindoor line on the page', async () => {
  const { page, done } = await opened(browser, { allowRemote: true })
  try {
    await page.locator('[data-notice="danger"]').waitFor()
    assert.match(
      (await page.locator('[data-notice="danger"]').textContent()) ?? '',
      /Anyone who can reach this page/,
    )
  } finally {
    await done()
  }
})

void test('AC-39: a guard reporting live mode shows no fakes pill on the page', async () => {
  const { page, done } = await opened(browser, { mode: 'live' })
  try {
    await page.getByRole('heading', { level: 1 }).waitFor()
    assert.equal(await page.locator('[data-badge="fakes"]').count(), 0)
  } finally {
    await done()
  }
})
