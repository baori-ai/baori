import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import type { Plan } from '@baori/contract'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { refundPlan } from './events-support.js'
import { MARKUP, markupPlan } from './page-support.js'
import { numberedSteps, planParts } from '../src/state/parts/plan-parts.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

/** The guard reads the console already makes; Source adds none. */
const KNOWN_READS = new Set([
  '/api/agents',
  '/api/agents/refund',
  '/api/runs',
  '/api/approvals',
  '/api/parked',
  '/api/runs/codes',
  '/api/learning/learned',
  '/api/brain/board',
  '/api/controls',
  '/api/step-tests',
])

const sourcePage = async (plan: Plan = refundPlan(), colorScheme: 'light' | 'dark' = 'light') => {
  const opened = await openShell(browser, { hash: '#source', colorScheme, guard: { plan } })
  await opened.page.getByRole('heading', { level: 1, name: 'Source' }).waitFor()
  return opened
}

const reads = (page: Page): string[] => {
  const seen: string[] = []
  page.on('request', (request) => {
    const { pathname } = new URL(request.url())
    if (pathname.startsWith('/api/')) seen.push(pathname)
  })
  return seen
}

void test('AC-46 AC-50: Read as steps shows every numbered step once in its part, sentence above code', async () => {
  const plan = refundPlan()
  for (const colorScheme of ['light', 'dark'] as const) {
    const { page, done } = await sourcePage(plan, colorScheme)
    try {
      await expect(page.getByRole('button', { name: 'Read as steps' })).toHaveAttribute(
        'aria-pressed',
        'true',
      )
      for (const part of planParts(plan)) {
        const list = page.getByRole('list', { name: `Part ${String(part.number)}, ${part.name}` })
        const numbers = await list
          .locator('[data-step]')
          .evaluateAll((items) => items.map((item) => Number(item.getAttribute('data-step'))))
        assert.deepEqual(
          numbers,
          part.steps.map(({ number }) => number),
        )
      }
      assert.equal(
        await page.getByRole('main').locator('[data-step]').count(),
        numberedSteps(plan.steps).length,
      )
      const waitAt = numberedSteps(plan.steps).find(({ path }) => path === 'wait')?.number
      const wait = page.getByRole('main').locator(`[data-step="${String(waitAt)}"]`)
      await expect(wait.getByRole('paragraph')).toHaveText('Wait 10 minutes')
      await expect(wait.locator('[data-code]')).toHaveText('wait · wait · for 10m')
      const order = await wait.evaluate((item) =>
        [...item.querySelectorAll('p, [data-code]')].map((node) => node.tagName),
      )
      assert.deepEqual(order, ['P', 'CODE'])
      const [across, down] = await wait.evaluate((item) => {
        const { width, height } = (item.firstElementChild as HTMLElement).getBoundingClientRect()
        return [width, height]
      })
      assert.equal(across, down, 'the step number is a small circle, not a tall pill')
      await expect(page.getByRole('main').locator('[data-step="5"]')).toContainText('Both at once')
      assert.deepEqual(await axeViolations(page), [])
    } finally {
      await done()
    }
  }
})

void test('AC-47 AC-48: Read the file shows the compiled plan read-only with step numbers and no new read', async () => {
  const plan = refundPlan()
  const { page, done } = await sourcePage(plan)
  try {
    const seen = reads(page)
    await page.getByRole('button', { name: 'Read the file' }).click()
    const file = page.getByRole('region', { name: 'The compiled plan' })
    await expect(file).toContainText('The compiled plan of Refund, version 1.0.0')
    await expect(file).toContainText('Read-only')
    const text = await file
      .getByLabel('Plan file')
      .evaluate((pre) =>
        [...pre.querySelectorAll('[data-line-text]')].map((line) => line.textContent).join('\n'),
      )
    assert.deepEqual(JSON.parse(text), plan)
    const margin = await file
      .locator('[data-line-step]')
      .evaluateAll((lines) => lines.map((line) => Number(line.getAttribute('data-line-step'))))
    assert.deepEqual(
      margin,
      numberedSteps(plan.steps).map(({ number }) => number),
    )
    assert.equal(await file.locator('textarea, input, [contenteditable="true"]').count(), 0)
    assert.deepEqual(await axeViolations(page), [])
    assert.deepEqual(
      seen.filter((path) => !KNOWN_READS.has(path)),
      [],
    )
  } finally {
    await done()
  }
})

void test('AC-43 AC-44: markup in a step title and condition label shows as literal text on Source', async () => {
  const { page, done } = await sourcePage(markupPlan())
  try {
    await expect(page.getByRole('main').getByText(MARKUP, { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Read the file' }).click()
    await expect(page.getByRole('region', { name: 'The compiled plan' })).toContainText(MARKUP)
    assert.equal(await page.locator('main img').count(), 0)
  } finally {
    await done()
  }
})
