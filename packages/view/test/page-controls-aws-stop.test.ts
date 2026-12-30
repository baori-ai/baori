import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import { controlTable, type Controls } from '@baori/contract'

import { NOT_LOWERED, NOT_RESTORED } from '../src/state/controls/capacity.js'
import { requireFreshBundle } from './bundle-support.js'
import { footer, fulfil, openControls, type Held } from './support/controls-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const AT = '2026-12-30T12:00:00Z'

const stopped = (capacity: NonNullable<Controls['capacity']>): Controls => ({
  state: {
    action: 'emergencyStop',
    revision: 1,
    who: 'sara through the location gate',
    at: AT,
    reason: 'a leak',
  },
  table: controlTable,
  capacity,
})

const card = (page: Page) => page.locator('[data-control-state]')
const undo = (page: Page) => page.locator('[data-control="undoEmergencyStop"]')

void test('AC-91: a failed cap, an unreadable state and a failed restore each have their own sentence', async () => {
  const held: Held = { answer: stopped('notLowered'), posts: [], refuse: NOT_RESTORED }
  const { page, done } = await openControls(browser, held)
  try {
    await expect(card(page)).toContainText(
      `Emergency stop is in force, applied by sara through the location gate at ${AT}.`,
    )
    await expect(card(page)).toContainText('Reason: a leak')
    await expect(card(page)).toContainText('New runs: Refused at once')
    await expect(card(page)).toContainText(NOT_LOWERED)
    await expect(page.locator('body')).not.toContainText('No control is in force')

    held.answer = undefined
    await expect(card(page)).toContainText('The control state is unknown', { timeout: 15_000 })
    await expect(card(page)).toContainText(`Last known: Emergency stop, applied at ${AT}.`)
    await expect(card(page)).not.toContainText(NOT_LOWERED)
    await expect(page.locator('body')).not.toContainText('No control is in force')

    held.answer = stopped('lowered')
    await expect(undo(page)).toBeEnabled({ timeout: 15_000 })
    await expect(card(page)).not.toContainText('The capacity')
    held.answer = stopped('restoreFailed')
    await undo(page).click()
    await expect(page.locator('[data-control-refusal]')).toHaveText(NOT_RESTORED)
    await expect(card(page)).toContainText(NOT_RESTORED)
    await expect(undo(page)).toBeEnabled()
    await expect(page.locator('body')).not.toContainText('No control is in force')
    assert.deepEqual(held.posts, ['undoEmergencyStop'])
  } finally {
    await done()
  }
})

void test('AC-91: while the stop lasts the page closes the run stream and reads only the controls', async () => {
  const held: Held = {
    answer: { state: { action: 'none', revision: 0 }, table: controlTable },
    posts: [],
  }
  const { page, done } = await openControls(browser, held)
  try {
    const run = {
      id: 'run_1',
      agent: 'refund',
      state: 'running',
      created: AT,
      pendingApprovals: 0,
    }
    await page.route('**/api/runs', (route) => fulfil(route, 200, { runs: [run] }))
    const streams: string[] = []
    let ended = 0
    page.on('request', (request) => {
      if (request.url().includes('/events')) streams.push(request.url())
    })
    page.on('requestfailed', (request) => {
      if (request.url().includes('/events')) ended += 1
    })
    // The stream stays open: its answer never comes, as a run with nothing new to say.
    await page.route('**/api/runs/*/events**', () => undefined)
    await page.goto(page.url().replace('#controls', '?run=run_1#live'))
    await page.reload()
    await expect.poll(() => streams.length, { timeout: 15_000 }).toBeGreaterThan(0)
    const before = ended

    held.answer = stopped('lowered')
    await expect(footer(page)).toHaveText(/Emergency stop/u, { timeout: 15_000 })
    await expect.poll(() => ended).toBe(before + 1)
    const opened = streams.length
    const others: string[] = []
    page.on('request', (request) => {
      const { pathname } = new URL(request.url())
      if (pathname.startsWith('/api/') && pathname !== '/api/controls') others.push(pathname)
    })
    await page.waitForTimeout(7_000)
    assert.deepEqual(others, [])
    assert.equal(streams.length, opened)

    held.answer = { state: { action: 'none', revision: 2 }, table: controlTable }
    await expect.poll(() => streams.length, { timeout: 15_000 }).toBeGreaterThan(opened)
  } finally {
    await done()
  }
})
