import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Route } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { sidebarOf } from './console-support.js'
import { fulfil, none, openControls, type Held, type OpenWith } from './support/controls-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const openWith: OpenWith = (held, board) => openControls(browser, held, board)

void test('AC-32 AC-33: leaving drops an open confirm and a half-typed key; a given key is never shown back or kept', async () => {
  const held: Held = { answer: none(), posts: [] }
  const { page, done } = await openWith(held)
  try {
    const said: string[] = []
    page.on('console', (message) => said.push(message.text()))
    await page.locator('[data-control="emergencyStop"]').click()
    const field = page.getByLabel('Key for a real guard')
    await field.fill('half-typed-secret')
    await sidebarOf(page).getByRole('link', { name: 'Living view' }).click()
    await sidebarOf(page).getByRole('link', { name: 'Controls' }).click()
    await page.getByRole('heading', { level: 1, name: 'Controls' }).waitFor()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(field).toHaveValue('')
    assert.deepEqual(held.posts, [])
    await field.fill('kept-secret-key')
    await page.getByRole('button', { name: 'Use this key' }).click()
    await expect(field).toHaveValue('')
    assert.equal(new URL(page.url()).hash, '#controls')
    const local = await page.evaluate(() =>
      Object.keys(localStorage)
        .map((name) => `${name}=${localStorage.getItem(name) ?? ''}`)
        .join(';'),
    )
    assert.doesNotMatch(local, /secret/)
    assert.doesNotMatch((await page.locator('body').textContent()) ?? '', /secret/)
    assert.ok(said.every((line) => !line.includes('secret')))
  } finally {
    await done()
  }
})

const boardFails = (status: number) => (route: Route) =>
  fulfil(route, status, { error: 'The brain is not answering.' })

void test('AC-34: no board route leaves Stuck or unhandled out; a failed read says so with Try again', async () => {
  const absent = await openWith({ answer: none(), posts: [] }, boardFails(404))
  try {
    await absent.page.getByRole('region', { name: 'Access key' }).waitFor()
    await absent.page.waitForResponse('**/api/brain/board').catch(() => undefined)
    await expect(absent.page.getByRole('region', { name: 'Stuck or unhandled' })).toHaveCount(0)
  } finally {
    await absent.done()
  }
  const failing = await openWith({ answer: none(), posts: [] }, boardFails(500))
  try {
    const stuck = failing.page.getByRole('region', { name: 'Stuck or unhandled' })
    await expect(stuck).toContainText('The board could not be read.')
    await expect(stuck.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expect(stuck.locator('[data-problem]')).toHaveCount(0)
  } finally {
    await failing.done()
  }
})

void test('AC-34: a served board lists what is stuck and what no agent handles, from the guard only', async () => {
  const board = {
    empty: false,
    groups: [],
    kinds: [],
    stuck: [{ id: 'ticket-4790', kind: 'refund', group: 'work', state: 'failed', days: 5 }],
    stuckAll: 1,
    unhandled: [{ kind: 'address', what: 'address changed', count: 3 }],
    joinFlags: 0,
    queued: 0,
  }
  const { page, done } = await openWith({ answer: none(), posts: [] }, (route) =>
    fulfil(route, 200, board),
  )
  try {
    const stuck = page.getByRole('region', { name: 'Stuck or unhandled' })
    await expect(stuck.locator('[data-problem="Stuck"]')).toContainText('ticket-4790')
    await expect(stuck.locator('[data-problem="No agent"]')).toContainText('address changed')
  } finally {
    await done()
  }
})
