import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { startFakeGuard, type FakeGuard } from './fake-guard.js'
import { heldRow, plan } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const CODE = 'output_invalid'

const failedRun = (at: number): object => ({
  id: `run_bad_${String(at).padStart(3, '0')}`,
  agent: 'refund',
  status: 'failed',
  errorCode: CODE,
  created: '2026-11-06T00:00:00Z',
  cost: { amount: 0, tokens: 0, called: false },
})

const FAILED = Array.from({ length: 150 }, (_, at) => failedRun(at))

const searched = (query: URLSearchParams): object => {
  const found = FAILED.filter(() => query.get('code') === CODE && query.get('status') !== 'running')
  const first = query.get('cursor') === 'c1' ? 100 : 0
  const next = first === 0 && found.length > 100 ? 'c1' : undefined
  return { runs: found.slice(first, first + 100), next }
}

const opened = async (): Promise<{ page: Page; guard: FakeGuard }> => {
  const guard = await startFakeGuard({
    plan,
    mode: 'fakes',
    runs: [heldRow],
    codes: [{ code: CODE, runs: 150, description: 'The output did not match its schema.' }],
    search: searched,
  })
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(10_000)
  await page.goto(guard.url)
  await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
  return { page, guard }
}

const closing = async ({ page, guard }: { page: Page; guard: FakeGuard }): Promise<void> => {
  await page.close()
  await guard.close()
}

void test('AC-28, AC-30: a failed run is found by its error code in two clicks', async () => {
  const open = await opened()
  const { page } = open
  try {
    const code = page.locator(`[data-code="${CODE}"]`)
    await expect(code).toContainText('150 runs')
    await expect(code).toContainText('did not match its schema')
    await code.click()
    await expect(code).toHaveAttribute('aria-pressed', 'true')
    const row = page.locator('[data-rail="found"] [data-run="run_bad_000"]')
    await row.click()
    await expect(row).toHaveAttribute('aria-current', 'true')
    assert.match(page.url(), /code=output_invalid/u)
  } finally {
    await closing(open)
  }
})

void test('AC-31: the filters are reached by keyboard in order, each with a visible focus', async () => {
  const open = await opened()
  const { page } = open
  try {
    await page.getByRole('combobox', { name: 'Agent', exact: true }).focus()
    const reached: string[] = []
    for (let at = 0; at < 4; at += 1) {
      reached.push(
        await page.locator(':focus').evaluate((element) => {
          const outline = getComputedStyle(element).outlineStyle
          return `${element.id || (element.getAttribute('data-code') ?? '')} ${outline}`
        }),
      )
      await page.keyboard.press('Tab')
    }
    assert.deepEqual(reached, [
      'search-agent solid',
      'search-status solid',
      `${CODE} solid`,
      'search-from solid',
    ])
  } finally {
    await closing(open)
  }
})

void test('AC-32: the next page keeps the filters and the scroll, and a filter change starts over', async () => {
  const open = await opened()
  const { page } = open
  try {
    await page.locator(`[data-code="${CODE}"]`).click()
    const rows = page.locator('[data-rail="found"] [data-run]')
    await expect(rows).toHaveCount(100)
    const more = page.getByRole('button', { name: 'More runs' })
    await more.scrollIntoViewIfNeeded()
    const rail = page.getByRole('navigation', { name: 'Agents and runs' })
    const before = await rail.evaluate((element) => element.scrollTop)
    await more.click()
    await expect(rows).toHaveCount(150)
    assert.ok((await rail.evaluate((element) => element.scrollTop)) >= before)
    assert.match(page.url(), /code=output_invalid/u)
    await page.getByRole('combobox', { name: 'Status', exact: true }).selectOption('failed')
    await expect(rows).toHaveCount(100)
  } finally {
    await closing(open)
  }
})

void test('AC-22, AC-23: Enter submits the filter bar through its action and every chosen filter stays', async () => {
  const open = await opened()
  const { page } = open
  try {
    const bar = page.getByRole('form', { name: 'Search runs' })
    await page.locator(`[data-code="${CODE}"]`).click()
    await bar.getByLabel('Status').selectOption('failed')
    const from = bar.getByLabel('From')
    await from.fill('2026-11-01T08:30')
    let submitted = 0
    await page.exposeFunction('countSubmit', () => {
      submitted += 1
    })
    await bar.evaluate((form) => {
      form.addEventListener('submit', () => {
        void (window as unknown as { countSubmit: () => Promise<void> }).countSubmit()
      })
    })
    await from.press('Enter')
    await expect.poll(() => submitted).toBe(1)
    await expect(bar.getByLabel('Status')).toHaveValue('failed')
    await expect(from).toHaveValue('2026-11-01T08:30')
    await expect(page.locator(`[data-code="${CODE}"]`)).toHaveAttribute('aria-pressed', 'true')
    assert.match(page.url(), /code=output_invalid/u)
    assert.match(page.url(), /status=failed/u)
  } finally {
    await closing(open)
  }
})
