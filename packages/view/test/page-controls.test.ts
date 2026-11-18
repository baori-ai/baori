import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page, Route } from 'playwright'

import { controlTable, type Controls } from '@baori/contract'

import { requireFreshBundle } from './bundle-support.js'
import { startFakeGuard } from './fake-guard.js'
import { plan } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

/** A guard's controls API in the page: GET gives the state held here, a POST moves it or refuses it. */
interface Held {
  answer: Controls | undefined
  posts: string[]
  refuse?: string
  hold?: Promise<void>
}

const fulfil = async (route: Route, status: number, body: object): Promise<void> => {
  await route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
}

const serveControls = async (page: Page, held: Held): Promise<void> => {
  await page.route('**/api/controls**', async (route) => {
    const request = route.request()
    if (request.method() === 'GET') {
      if (held.answer === undefined) await fulfil(route, 503, { error: 'the store is down' })
      else await fulfil(route, 200, held.answer)
      return
    }
    const action = new URL(request.url()).pathname.replace('/api/controls/', '')
    held.posts.push(action)
    await held.hold
    if (held.refuse !== undefined) {
      await fulfil(route, 409, { error: held.refuse })
      return
    }
    const state = { action: action as Controls['state']['action'], revision: 1, who: 'ops' }
    Object.assign(held, { answer: { state, table: controlTable } })
    await fulfil(route, 200, { state })
  })
}

const openWith = async (held: Held) => {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const guard = await startFakeGuard({ plan })
  page.setDefaultTimeout(10_000)
  await serveControls(page, held)
  await page.goto(guard.url)
  return {
    page,
    done: async () => {
      await page.close()
      await guard.close()
    },
  }
}

const none = (): Controls => ({ state: { action: 'none', revision: 0 }, table: controlTable })

void test('AC-38: the banner names the state in force, and says unknown when the read fails', async () => {
  const held: Held = {
    answer: {
      state: {
        action: 'pause',
        revision: 1,
        who: 'ops',
        at: '2026-11-18T12:00:00Z',
        reason: '<b>a deploy</b>',
      },
      table: controlTable,
    },
    posts: [],
  }
  const { page, done } = await openWith(held)
  try {
    const controls = page.locator('[data-controls]')
    await expect(controls).toContainText(
      'Pause is in force, applied by ops at 2026-11-18T12:00:00Z.',
    )
    await expect(controls).toContainText('Reason: <b>a deploy</b>')
    await expect(controls).toContainText('New runs: Queued for later')
    await expect(controls.locator('b')).toHaveCount(0)
    held.answer = undefined
    await page.reload()
    await expect(controls).toContainText('The control state is unknown')
    await expect(page.locator('[data-control]')).toHaveCount(0)
  } finally {
    await done()
  }
})

void test('AC-39: Stop asks to confirm with its row, disables the buttons while it applies, and shows a refusal', async () => {
  let release = (): void => undefined
  const held: Held = { answer: none(), posts: [], hold: new Promise((done) => (release = done)) }
  const { page, done } = await openWith(held)
  try {
    await expect(page.locator('[data-control]')).toHaveCount(3)
    await page.locator('[data-control="stop"]').click()
    const confirm = page.locator('[data-control-confirm="stop"]')
    await expect(confirm).toContainText('Parked runs: Cancelled, with a reason')
    await expect(confirm).toContainText('Tickets that arrive: Refused')
    assert.deepEqual(held.posts, [])
    await page.locator('[data-control-apply="stop"]').click()
    await expect(page.locator('[data-control="pause"]')).toBeDisabled()
    await expect(page.locator('[data-control="stop"]')).toHaveText('Applying')
    release()
    await expect(page.locator('[data-controls="stop"]')).toBeVisible()
    await expect(page.locator('[data-control="pause"]')).toHaveCount(0)
    await expect(page.locator('[data-control="undoStop"]')).toBeVisible()
    held.refuse = 'Stop is in force, applied by ops, so Stop cannot be applied.'
    await page.locator('[data-control="emergencyStop"]').click()
    await page.locator('[data-control-apply="emergencyStop"]').click()
    await expect(page.getByRole('alert').filter({ hasText: held.refuse })).toBeVisible()
    assert.deepEqual(held.posts, ['stop', 'emergencyStop'])
  } finally {
    await done()
  }
})

void test('AC-40: by keyboard alone focus moves into the confirmation and back, never onto Emergency stop', async () => {
  const held: Held = {
    answer: { ...none(), heldRuns: [{ id: 'run_held', agent: 'refund', status: 'held' }] },
    posts: [],
  }
  const { page, done } = await openWith(held)
  try {
    const opener = page.locator('[data-control="emergencyStop"]')
    await opener.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('button', { name: 'Cancel', exact: true })).toBeFocused()
    await expect(page.locator('[data-control-apply="emergencyStop"]')).not.toBeFocused()
    await page.keyboard.press('Escape')
    await expect(opener).toBeFocused()
    const release = page.locator('[data-control="release"]')
    await release.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Held runs' })).toBeFocused()
    await expect(page.locator('[data-held-run="run_held"]')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(release).toBeFocused()
    assert.deepEqual(held.posts, [])
  } finally {
    await done()
  }
})
