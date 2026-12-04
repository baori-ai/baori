import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import type { FakeOptions } from './fake-guard.js'
import { heldRow, pendingRow } from './page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const lesson = {
  id: 'faq-refunds',
  family: 'knowledge',
  set: 'faq',
  entry: 'refunds',
  version: 2,
  origin: 'learned',
  state: 'approved',
  evidence: ['run_41', '<b>run_42</b>'],
  approvedBy: 'sara',
  at: '2026-11-22T09:00:00Z',
}
const offOnce = { ...lesson, id: 'faq-tone', entry: 'tone', version: 1, state: 'off' }
const offTwice = { ...lesson, id: 'faq-wait', entry: 'wait', version: 3, state: 'off' }

const learnedPage = (guard: Partial<FakeOptions> = {}) =>
  openShell(browser, {
    hash: '#learned',
    guard: { learned: [lesson, offOnce, offTwice], ...guard },
  })

const group = (page: Page, name: RegExp) => page.getByRole('region', { name })
const switchOf = (page: Page, name: string) =>
  page.getByRole('switch', { name: `In use: faq / ${name}` })

/** Answers a lesson change on the page as the guard would, after an optional hold. */
const answerChange = async (
  page: Page,
  answer: { readonly status: number; readonly body: object },
  hold: Promise<void> = Promise.resolve(),
): Promise<string[]> => {
  const posted: string[] = []
  await page.route('**/api/learning/learned/*/*', async (route) => {
    if (route.request().method() !== 'POST') {
      await route.continue()
      return
    }
    posted.push(new URL(route.request().url()).pathname)
    await hold
    await route.fulfill({
      status: answer.status,
      contentType: 'application/json',
      body: JSON.stringify(answer.body),
    })
  })
  return posted
}

const challenge = {
  status: 401,
  body: {
    code: 'step_up_required',
    challenge: {
      id: 'a'.repeat(48),
      url: '/console/sign-in/start',
      expiresAt: '2099-01-01T00:00:00Z',
    },
  },
}

void test('AC-2 AC-35 AC-82: #learned opens with lessons under In use and Switched off, and a lesson shows its details', async () => {
  const { page, done } = await learnedPage()
  try {
    await page.getByRole('heading', { level: 1, name: 'What Momo learned' }).waitFor()
    await page.getByText('Lessons your agents use, in plain words.').waitFor()
    await expect(group(page, /^In use · 1$/).locator('[data-lesson]')).toHaveCount(1)
    await expect(group(page, /^Switched off · 2$/).locator('[data-lesson]')).toHaveCount(2)
    await page.getByRole('button', { name: /^faq \/ refunds/ }).click()
    const details = page.locator('[data-lesson-details="faq-refunds"]')
    await expect(details).toContainText('Learned from a lesson')
    await expect(details).toContainText('run_41, <b>run_42</b>')
    assert.equal(await details.locator('b').count(), 0)
    await details.getByRole('button', { name: 'Earlier versions' }).click()
    await expect(details.getByRole('list', { name: 'Earlier versions' })).toContainText('Version 2')
    await expect(details.getByRole('button', { name: 'Go back: faq / refunds' })).toBeVisible()
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})

void test('AC-36 AC-37: switching a lesson off waits for the guard, and only its answer moves the switch', async () => {
  let answer = (): void => undefined
  const answered = new Promise<void>((resolve) => (answer = resolve))
  const { page, done } = await learnedPage()
  try {
    const posted = await answerChange(
      page,
      { status: 200, body: { entry: { ...lesson, state: 'off', version: 3 } } },
      answered,
    )
    const on = switchOf(page, 'refunds')
    await expect(on).toHaveAttribute('aria-checked', 'true')
    await on.click()
    await expect(on).toHaveAttribute('aria-checked', 'true')
    answer()
    await expect(
      group(page, /^Switched off · 3$/).locator('[data-lesson="faq-refunds"]'),
    ).toBeVisible()
    await expect(switchOf(page, 'refunds')).toHaveAttribute('aria-checked', 'false')
    assert.deepEqual(posted, ['/api/learning/learned/faq-refunds/off'])
  } finally {
    await done()
  }
})

void test('AC-36 AC-38: a refused step-up leaves the lesson in use and says nothing changed', async () => {
  const { page, done } = await learnedPage()
  try {
    await answerChange(page, challenge)
    await switchOf(page, 'refunds').click()
    const prompt = page.getByRole('dialog', { name: 'Confirm it is you' })
    await prompt.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.locator('[data-lesson-problem]')).toContainText('Nothing changed.')
    await expect(switchOf(page, 'refunds')).toHaveAttribute('aria-checked', 'true')
    await expect(group(page, /^In use · 1$/).locator('[data-lesson="faq-refunds"]')).toBeVisible()
  } finally {
    await done()
  }
})

void test('AC-35 AC-36: a lesson shows its own text with its id quiet under it, and its details open on click', async () => {
  const told = { ...lesson, body: { title: 'Refunds over 100 need a lead' } }
  const off = { ...offOnce, body: { content: 'Offer store credit first.\nFor small orders.' } }
  const { page, done } = await openShell(browser, {
    hash: '#learned',
    guard: { learned: [told, off] },
  })
  try {
    const main = page.getByRole('button', { name: /^Refunds over 100 need a lead/ })
    await expect(main).toContainText('faq / refunds')
    await expect(main).toHaveAttribute('aria-expanded', 'false')
    await main.click()
    await expect(main).toHaveAttribute('aria-expanded', 'true')
    await expect(page.locator('[data-lesson-details="faq-refunds"]')).toBeVisible()
    const offSwitch = page.getByRole('switch', { name: 'In use: Offer store credit first.' })
    await expect(offSwitch).toHaveAccessibleDescription(/cannot be turned back on here/)
    const why = page.locator('[data-lesson="faq-tone"] [data-lesson-why]')
    const [switchBox, whyBox] = await Promise.all([offSwitch.boundingBox(), why.boundingBox()])
    assert.ok(switchBox !== null && whyBox !== null && whyBox.x > switchBox.x + switchBox.width)
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})

void test('AC-36 AC-38: an off lesson has a greyed switch that cannot turn it on, with one line why', async () => {
  const { page, done } = await learnedPage()
  try {
    const posted = await answerChange(page, { status: 200, body: {} })
    const once = switchOf(page, 'tone')
    await expect(once).toBeDisabled()
    await expect(once).toHaveAttribute('aria-checked', 'false')
    await expect(once).toHaveAccessibleDescription(
      'Switched off. It cannot be turned back on here.',
    )
    const twice = switchOf(page, 'wait')
    await expect(twice).toBeDisabled()
    await expect(twice).toHaveAccessibleDescription(/Open it and press Go back/)
    await once.click({ force: true })
    assert.deepEqual(posted, [])
    await page.getByRole('button', { name: /^faq \/ tone/ }).click()
    await expect(page.getByRole('button', { name: 'Go back: faq / tone' })).toHaveCount(0)
  } finally {
    await done()
  }
})

void test('AC-36 AC-37: Go back in the details turns an off lesson on only once the guard answers', async () => {
  const { page, done } = await learnedPage()
  try {
    const posted = await answerChange(page, {
      status: 200,
      body: { entry: { ...offTwice, state: 'approved', version: 4 } },
    })
    await page.getByRole('button', { name: /^faq \/ wait/ }).click()
    await page.getByRole('button', { name: 'Go back: faq / wait' }).click()
    await expect(switchOf(page, 'wait')).toHaveAttribute('aria-checked', 'true')
    await expect(group(page, /^In use · 2$/).locator('[data-lesson="faq-wait"]')).toBeVisible()
    assert.deepEqual(posted, ['/api/learning/learned/faq-wait/undo'])
  } finally {
    await done()
  }
})

void test('AC-39: a waiting lesson approval shows a banner that links to Needs you', async () => {
  const learn = { ...pendingRow, id: 'apr_learn', path: 'learn', approvers: ['approve-lessons'] }
  const { page, done } = await learnedPage({ runs: [heldRow], approvals: [learn] })
  try {
    const banner = page.getByRole('link', { name: /A new lesson waits for your approval/ })
    await expect(banner).toHaveAttribute('href', '#needs')
    await banner.click()
    await page.getByRole('heading', { level: 1, name: 'Needs you' }).waitFor()
  } finally {
    await done()
  }
})

void test('AC-73: a learned read that fails says so plainly with Try again, never a blank page', async () => {
  const { page, done } = await learnedPage({ failing: ['/api/learning/learned'] })
  try {
    const quiet = page.locator('[data-quiet="learned"]')
    await expect(quiet).toContainText('What Momo learned could not be loaded.')
    await expect(quiet.getByRole('button', { name: 'Try again' })).toBeVisible()
    assert.equal(await page.locator('[data-lesson]').count(), 0)
  } finally {
    await done()
  }
})
