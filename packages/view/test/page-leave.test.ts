import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell, sidebarOf } from './console-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

/** Counts every read the page makes, by the path it asks for. */
const countReads = (page: Page): Map<string, number> => {
  const reads = new Map<string, number>()
  page.on('request', (request) => {
    if (request.method() !== 'GET') return
    const { pathname } = new URL(request.url())
    reads.set(pathname, (reads.get(pathname) ?? 0) + 1)
  })
  return reads
}

const BOARD = '/api/brain/board'
const CONTROLS = '/api/controls'
const LEARNED = '/api/learning/learned'

/** Leaves the page by the sidebar's Living view link, as a person does. */
const leave = async (page: Page): Promise<void> => {
  await sidebarOf(page).getByRole('link', { name: 'Living view' }).click()
  await page.locator('[data-page="living-view"]:not([hidden])').waitFor()
}

void test('AC-76: leaving Controls stops its board reads and timers; the shared controls read keeps running', async () => {
  const { page, done } = await openShell(browser, { hash: '#controls', clock: true })
  const reads = countReads(page)
  try {
    await page.locator('[data-stuck]').waitFor()
    await page.clock.runFor(65_000)
    const boardWhileOn = reads.get(BOARD) ?? 0
    assert.ok(boardWhileOn >= 2, `the board was read ${String(boardWhileOn)} times on its page`)
    await leave(page)
    const boardAtLeave = reads.get(BOARD) ?? 0
    const controlsAtLeave = reads.get(CONTROLS) ?? 0
    await page.clock.runFor(120_000)
    assert.equal(reads.get(BOARD) ?? 0, boardAtLeave, 'the board kept reading after the page left')
    assert.ok(
      (reads.get(CONTROLS) ?? 0) > controlsAtLeave,
      'the shared controls read stopped with the page',
    )
  } finally {
    await done()
  }
})

void test('AC-76: leaving What Momo learned makes no more lesson reads', async () => {
  let reads = new Map<string, number>()
  const { page, done } = await openShell(browser, {
    hash: '#learned',
    clock: true,
    guard: { learned: [{ id: 'faq-refunds' }] },
    beforeLoad: (opened) => {
      reads = countReads(opened)
    },
  })
  try {
    await page.getByRole('heading', { name: 'What Momo learned', level: 1 }).waitFor()
    await page.clock.runFor(5_000)
    assert.ok((reads.get(LEARNED) ?? 0) >= 1, 'the page never read its lessons')
    await leave(page)
    const atLeave = reads.get(LEARNED) ?? 0
    await page.clock.runFor(120_000)
    assert.equal(reads.get(LEARNED) ?? 0, atLeave, 'the lessons kept reading after the page left')
  } finally {
    await done()
  }
})
