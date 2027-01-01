import assert from 'node:assert/strict'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import { controlTable, type Controls } from '@baori/contract'

import { NOT_LOWERED, NOT_RESTORED } from '../../src/state/controls/capacity.js'
import { footer, fulfil, openControls, type Held } from './controls-support.js'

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

/** AC-91: a cap not lowered, a state nobody can read and a cap not put back each read as what they are. */
export async function capacityHasItsOwnWords(browser: Browser): Promise<void> {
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
}

const run = {
  id: 'run_1',
  agent: 'refund',
  state: 'running',
  created: AT,
  pendingApprovals: 0,
}

/** Counts the run streams the page opened, and those it closed or lost. */
const watchStreams = (page: Page): { opened: number; ended: number } => {
  const streams = { opened: 0, ended: 0 }
  page.on('request', (request) => {
    if (request.url().includes('/events')) streams.opened += 1
  })
  page.on('requestfailed', (request) => {
    if (request.url().includes('/events')) streams.ended += 1
  })
  return streams
}

/** Counts the reads of the controls from now on, and names every other read. */
const watchReads = (page: Page): { controls: number; others: string[] } => {
  const asked = { controls: 0, others: [] as string[] }
  page.on('request', (request) => {
    const { pathname } = new URL(request.url())
    if (pathname === '/api/controls') asked.controls += 1
    else if (pathname.startsWith('/api/')) asked.others.push(pathname)
  })
  return asked
}

/** AC-91: the run stream closes while the stop lasts, and the page asks for nothing but the controls. */
export async function readsOnlyTheControls(browser: Browser): Promise<void> {
  const held: Held = {
    answer: { state: { action: 'none', revision: 0 }, table: controlTable },
    posts: [],
  }
  const { page, done } = await openControls(browser, held)
  try {
    await page.route('**/api/runs', (route) => fulfil(route, 200, { runs: [run] }))
    const streams = watchStreams(page)
    await page.route('**/api/runs/*/events**', () => undefined)
    await page.goto(page.url().replace('#controls', '?run=run_1#live'))
    await page.reload()
    await expect.poll(() => streams.opened, { timeout: 15_000 }).toBeGreaterThan(0)
    const before = streams.ended

    held.answer = stopped('lowered')
    await expect(footer(page)).toHaveText(/Emergency stop/u, { timeout: 15_000 })
    await expect.poll(() => streams.ended).toBe(before + 1)
    const { opened } = streams
    const asked = watchReads(page)
    await expect.poll(() => asked.controls, { timeout: 30_000 }).toBeGreaterThan(1)
    assert.deepEqual(asked.others, [])
    assert.equal(streams.opened, opened)

    held.answer = { state: { action: 'none', revision: 2 }, table: controlTable }
    await expect.poll(() => streams.opened, { timeout: 15_000 }).toBeGreaterThan(opened)
  } finally {
    await done()
  }
}
