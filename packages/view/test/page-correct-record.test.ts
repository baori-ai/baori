import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

interface Answer {
  readonly status: number
  readonly body: object
}

const shown: Answer = {
  status: 200,
  body: {
    records: [{ memory: 'notes', fields: { topic: '<b>refund</b>', visits: 3 } }],
  },
}
const challenge: Answer = {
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

/** Opens the page with the guard's answers to show and to each correction in turn, and keeps every sent body. */
const correctPage = async (
  show: Answer,
  corrections: Answer[] = [],
): Promise<{ page: Page; sent: unknown[]; done: () => Promise<void> }> => {
  const { page, done } = await openShell(browser, { hash: '#learned', guard: { learned: [] } })
  const sent: unknown[] = []
  await page.route('**/api/subjects/*', async (route) => {
    const correcting = route.request().url().endsWith('/correct')
    if (correcting) sent.push(route.request().postDataJSON())
    const answer = correcting ? (corrections.shift() ?? shown) : show
    await route.fulfill({
      status: answer.status,
      contentType: 'application/json',
      body: JSON.stringify(answer.body),
    })
  })
  await page.getByLabel('Their id').fill('c-42')
  await page.getByRole('button', { name: 'Show what is remembered' }).click()
  return { page, sent, done }
}

const newText = (page: Page) => page.getByLabel('New text for notes.topic')
const correctButton = (page: Page) => page.getByRole('button', { name: 'Correct this record' })
const seen = (page: Page) => page.locator('[data-record-seen]')

void test('AC-143: the old text stands beside a labelled field, and a correction sends both texts', async () => {
  const { page, sent, done } = await correctPage(shown, [{ status: 200, body: {} }])
  try {
    await expect(seen(page)).toHaveText('<b>refund</b>')
    await expect(page.locator('[data-record]')).toHaveCount(1)
    await expect(correctButton(page)).toBeDisabled()
    await newText(page).fill('a new shirt')
    await correctButton(page).click()
    await expect(page.locator('[data-correct]')).toContainText('Corrected.')
    await expect(seen(page)).toHaveText('a new shirt')
    assert.deepEqual(sent, [
      {
        kind: 'customer',
        id: 'c-42',
        record: 'notes.topic',
        text: 'a new shirt',
        expected: '<b>refund</b>',
      },
    ])
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})

void test('AC-143: a record that changed meanwhile shows its newer text and keeps the typed one', async () => {
  const changed = { status: 409, body: { error: 'the record changed', current: 'a blue shirt' } }
  const { page, sent, done } = await correctPage(shown, [changed, { status: 200, body: {} }])
  try {
    await newText(page).fill('a new shirt')
    await correctButton(page).click()
    await expect(page.locator('[data-record]').getByRole('alert')).toContainText(
      'nothing was corrected',
    )
    await expect(seen(page)).toHaveText('a blue shirt')
    await expect(newText(page)).toHaveValue('a new shirt')
    await correctButton(page).click()
    await expect(seen(page)).toHaveText('a new shirt')
    assert.equal((sent[1] as { expected: string }).expected, 'a blue shirt')
  } finally {
    await done()
  }
})

void test('AC-143: a cancelled step-up corrects nothing and keeps the old and the typed text', async () => {
  const { page, done } = await correctPage(shown, [challenge])
  try {
    await newText(page).fill('a new shirt')
    await correctButton(page).click()
    const prompt = page.getByRole('dialog', { name: 'Confirm it is you' })
    await prompt.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.locator('[data-record]').getByRole('alert')).toBeVisible()
    await expect(seen(page)).toHaveText('<b>refund</b>')
    await expect(newText(page)).toHaveValue('a new shirt')
  } finally {
    await done()
  }
})

void test('AC-143: a person without the right sees the refusal, and an empty answer says so', async () => {
  const refused = await correctPage({ status: 403, body: { error: 'you may not do this' } })
  try {
    await expect(refused.page.locator('[data-correct]').getByRole('alert')).toHaveText(
      'you may not do this',
    )
    await expect(refused.page.locator('[data-record]')).toHaveCount(0)
  } finally {
    await refused.done()
  }
  const none = await correctPage({ status: 200, body: { records: [] } })
  try {
    await expect(none.page.locator('[data-correct]')).toContainText('No text is remembered')
  } finally {
    await none.done()
  }
})
