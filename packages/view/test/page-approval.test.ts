import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { custom, made, stepRef } from './events-support.js'
import { holdOpen, startedRuns } from './page-support.js'
import { liveWord, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const approveButton = '.approve'
const amount = '#change-amount'
const answerPosts = (urls: readonly { url: string }[]): number =>
  urls.filter(({ url }) => url.startsWith('/api/approvals')).length

void test('AC-23: space typed in the amount field types and starts no run', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    await page.locator(amount).fill('')
    await page.focus(amount)
    await page.keyboard.type('1 2')
    assert.equal(await page.inputValue(amount), '1 2')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-24: a refusal shows the guard sentence under the field, values stay, one answer per revision', async () => {
  const sentence = 'a change must keep a number between zero and what was proposed'
  const { page, guard, done } = await holdOpen(browser, {
    onAnswer: () => ({ status: 400, body: { error: sentence } }),
  })
  try {
    await page.locator(amount).fill('a lot')
    await page.evaluate((selector) => {
      const button = document.querySelector<HTMLButtonElement>(selector)
      button?.click()
      button?.click()
    }, approveButton)
    await page.locator('[data-refused]').waitFor()
    assert.equal(await page.locator('[data-refused]').textContent(), sentence)
    assert.equal(await page.inputValue(amount), 'a lot')
    assert.equal(answerPosts(guard.posts), 1)
    await page.locator(`${approveButton}:not([disabled])`).waitFor()
    await page.locator(approveButton).click()
    assert.equal(answerPosts(guard.posts), 1)
    assert.equal(
      await page.locator('[data-step="largeRefund"]').getAttribute('data-status'),
      'idle',
    )
    await page.locator('.fresh').click()
    assert.equal(await page.locator('[data-card="approval"]').count(), 1)
    const body = guard.posts[0]?.body as {
      change: { amount: string }
      by: string
      via: string
      revision: number
    }
    assert.deepEqual(
      [body.change.amount, body.by, body.via, body.revision],
      ['a lot', 'sara', 'view', 1],
    )
  } finally {
    await done()
  }
})

void test('AC-25: with the card open approval.expired disables Approve, shows its sentence and the diagram follows', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    guard.push(
      custom(3, 'approval.expired', { approvalId: 'apr_1', reason: 'no approval within 2 days' }),
    )
    guard.push(
      made(4, {
        type: 'STEP_FINISHED',
        stepName: 'largeRefund',
        step: stepRef('largeRefund', 'approval'),
        status: 'stopped',
        error: 'no approval within 2 days',
      }),
    )
    await page.locator(`${approveButton}[disabled]`).waitFor()
    assert.match((await page.locator('.panel').textContent()) ?? '', /no approval within 2 days/)
    await page.locator('[data-step="largeRefund"][data-status="stopped"]').waitFor()
  } finally {
    await done()
  }
})

void test('AC-26: escape closes the panel, returns focus to the node, keeps it pending and a click reopens it', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    await page.waitForFunction(() => {
      const box = document.querySelector('[data-step="largeRefund"]')?.getBoundingClientRect()
      return box !== undefined && box.left >= 0 && box.right <= window.innerWidth
    })
    await page.focus(amount)
    await page.keyboard.press('Escape')
    await page.waitForFunction(
      () =>
        document.querySelector('.panel') === null &&
        document.activeElement?.getAttribute('data-step') === 'largeRefund',
    )
    assert.equal(await page.locator('.panel').count(), 0)
    assert.equal(
      await page.evaluate(() => document.activeElement?.getAttribute('data-step')),
      'largeRefund',
    )
    assert.equal(answerPosts(guard.posts), 0)
    await page.locator('[data-step="largeRefund"]').click({ force: true })
    await page.locator('[data-card="approval"]').waitFor()
    assert.equal(await page.evaluate(() => document.activeElement?.tagName), 'H2')
  } finally {
    await done()
  }
})

void test('AC-26: hold, answer, finish and failure reach a polite region, with no per second announcement', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    assert.equal(await page.locator('[aria-live="polite"]:not([data-caption])').count(), 1)
    await liveWord(page, 'The run is holding at the approval.')
    assert.equal(await page.locator('[aria-live="polite"] [data-countdown]').count(), 0)
    guard.push(
      custom(3, 'approval.answered', {
        approvalId: 'apr_1',
        decision: 'approved',
        by: 'local developer',
      }),
    )
    guard.push(made(4, { type: 'STEP_STARTED', stepName: 'x', step: stepRef('x') }))
    await liveWord(page, 'The approval was answered, and the run goes on.')
    guard.push(made(5, { type: 'RUN_ERROR', message: 'The worker is gone.' }))
    await liveWord(page, 'The run failed.')
  } finally {
    await done()
  }
})

void test('FR-1: with no approvers name the card asks for one and sends nothing, then sends the typed name and keeps it', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    assert.equal(await page.inputValue('#answer-by'), 'sara')
    await page.locator('#answer-by').fill(' ')
    await page.locator(approveButton).click()
    await page.locator('[data-problem]').waitFor()
    assert.equal(await page.locator('#answer-by').getAttribute('aria-invalid'), 'true')
    assert.equal(answerPosts(guard.posts), 0)
    await page.locator('#answer-by').fill('omar')
    assert.equal(await page.locator('[data-problem]').count(), 0)
    await Promise.all([
      page.waitForResponse((response) => response.url().endsWith('/apr_1')),
      page.locator(approveButton).click(),
    ])
    assert.equal((guard.posts[0]?.body as { by: string }).by, 'omar')
    assert.equal(await page.evaluate(() => sessionStorage.getItem('baori.answerer')), 'omar')
  } finally {
    await done()
  }
})
