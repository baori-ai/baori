import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import type { Plan } from '@baori/contract'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { refundPlan } from './events-support.js'
import { MARKUP, markupPlan } from './page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const policiesPage = (plan: Plan = refundPlan(), colorScheme: 'light' | 'dark' = 'light') =>
  openShell(browser, { hash: '#policies', colorScheme, guard: { plan } })

const groupHeading = (page: Page, name: string) =>
  page.getByRole('heading', { level: 3, name, exact: true })

const valueField = (page: Page) => page.getByLabel('order.total', { exact: true })
const answerOf = (page: Page) => page.getByRole('status').filter({ has: page.locator('b') })

void test('AC-2 AC-40 AC-45: #policies shows the agent, its groups and closed rules on single steps', async () => {
  for (const colorScheme of ['light', 'dark'] as const) {
    const { page, done } = await policiesPage(refundPlan(), colorScheme)
    try {
      await page.getByRole('heading', { level: 1, name: 'Policies' }).waitFor()
      await expect(page.getByRole('tab', { name: 'Refund' })).toHaveAttribute(
        'aria-selected',
        'true',
      )
      await expect(page.getByText('Refund agent · medium risk · owned by support')).toBeVisible()
      await expect(
        page.getByRole('heading', { level: 2, name: /^Decide whether a ticket/ }),
      ).toBeVisible()
      for (const name of ['Never', 'Asks a person', 'May spend', 'May use', 'Data'])
        await expect(groupHeading(page, name)).toBeVisible()
      await expect(page.getByRole('list', { name: 'May spend' })).toContainText(
        'Up to 200 EUR a month',
      )
      const steps = page.getByRole('list', { name: 'Rules on single steps' })
      await expect(steps).toBeHidden()
      await page.getByText('Rules on single steps').click()
      await expect(steps).toBeVisible()
      await expect(steps).toContainText('Wait 10 minutes')
      await expect(steps).toContainText('Waits 10m')
      assert.deepEqual(await axeViolations(page), [])
    } finally {
      await done()
    }
  }
})

void test('AC-41 AC-42: Try it answers 100, 99 and 101 by the plan check, and a word asks for a number', async () => {
  const { page, done } = await policiesPage()
  try {
    await page.getByRole('heading', { name: 'Try it: what would the agent do?' }).waitFor()
    for (const [value, said] of [
      ['100', 'Goes on alone'],
      ['99', 'Goes on alone'],
      ['101', 'Asks support-lead'],
    ] as const) {
      await valueField(page).fill(value)
      await expect(answerOf(page)).toContainText(said)
    }
    await valueField(page).fill('lots')
    await expect(page.getByText('Enter a number, like 250')).toBeVisible()
    await expect(valueField(page)).toHaveAccessibleDescription('Enter a number, like 250')
    await expect(page.locator('[data-answer="none"]')).toHaveText('')
    await valueField(page).fill('250')
    await expect(page.getByText('Enter a number, like 250')).toHaveCount(0)
    await expect(answerOf(page)).toContainText('Asks support-lead')
  } finally {
    await done()
  }
})

void test('AC-40 AC-41: a plan with no budget and no approvals leaves those groups and Try it out', async () => {
  const plain = refundPlan()
  const steps = plain.steps.filter(({ kind }) => kind !== 'approval') as Plan['steps']
  const { page, done } = await policiesPage({
    ...plain,
    budget: undefined,
    steps,
  } as unknown as Plan)
  try {
    await groupHeading(page, 'Never').waitFor()
    await expect(groupHeading(page, 'May spend')).toHaveCount(0)
    await expect(groupHeading(page, 'Asks a person')).toHaveCount(0)
    await expect(
      page.getByRole('heading', { name: 'Try it: what would the agent do?' }),
    ).toHaveCount(0)
  } finally {
    await done()
  }
})

void test('AC-43 AC-44: markup in a step title and condition label shows as literal text', async () => {
  const { page, done } = await policiesPage(markupPlan())
  try {
    await expect(page.getByRole('list', { name: 'Asks a person' })).toContainText(
      `support-lead approve ${MARKUP}`,
    )
    await page.getByText('Rules on single steps').click()
    await expect(page.getByRole('list', { name: 'Rules on single steps' })).toContainText(MARKUP)
    await valueField(page).fill('101')
    await expect(answerOf(page)).toContainText(MARKUP)
    assert.equal(await page.locator('main img').count(), 0)
  } finally {
    await done()
  }
})
