import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page, Route } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { custom } from './events-support.js'
import { answerPosts, asked, holdOpen, opened, pendingRow, started } from './page-support.js'
import { focusedText } from './console-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const SIGN_IN = '/console/sign-in/start?fresh=1'
const TITLE = 'Sign in again to answer'
const askSignIn = () => ({
  status: 403,
  body: { error: 'a high-risk approval needs you to sign in again', signIn: SIGN_IN },
})

const phaseOf = (page: Page): Promise<string | null> =>
  page.locator('[data-reconfirm]').getAttribute('data-reconfirm')

const waitPhase = (page: Page, phase: string): Promise<unknown> =>
  page.locator(`[data-reconfirm="${phase}"]`).waitFor()

const approveByKeyboard = async (page: Page): Promise<void> => {
  await page.getByRole('button', { name: 'Approve', exact: true }).focus()
  await page.keyboard.press('Enter')
}

void test('AC-32, AC-29: the refusal is announced, focus moves to the prompt by keyboard and back to the card', async () => {
  const { page, guard, done } = await holdOpen(browser, { onAnswer: askSignIn })
  try {
    await approveByKeyboard(page)
    await waitPhase(page, 'asked')
    assert.equal(await focusedText(page), TITLE)
    assert.match((await page.getByRole('alert').textContent()) ?? '', /not sent.*still open/su)
    assert.equal(await page.locator('[data-refused]').count(), 0)
    await page.keyboard.press('Tab')
    assert.equal(await focusedText(page), 'Sign in again')
    await page.keyboard.press('Tab')
    assert.equal(await focusedText(page), 'Not now')
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme })
      assert.deepEqual(await axeViolations(page), [], scheme)
    }
    await page.keyboard.press('Enter')
    await waitPhase(page, 'cancelled')
    assert.equal(await focusedText(page), 'This run is holding for you')
    assert.equal(
      await page.getByRole('status').filter({ hasText: 'Answer not sent' }).textContent(),
      'Answer not sent. The approval is still open.',
    )
    assert.equal(answerPosts(guard), 1)
  } finally {
    await done()
  }
})

/** Reports each phase the prompt shows, with its words, even while the page is leaving for the sign-in. */
const watchPhases = async (
  page: Page,
  seen: (phase: string, words: string) => void,
): Promise<void> => {
  await page.exposeFunction('baoriPhase', seen)
  await page.evaluate(() => {
    const report = (globalThis as unknown as { baoriPhase: (p: string, w: string) => void })
      .baoriPhase
    new MutationObserver(() => {
      const prompt = document.querySelector('[data-reconfirm]')
      report(
        prompt?.getAttribute('data-reconfirm') ?? '',
        prompt?.querySelector('p')?.textContent ?? '',
      )
    }).observe(document.body, {
      subtree: true,
      childList: true,
      attributes: true,
      characterData: true,
    })
  })
}

void test('AC-30, AC-31: waiting for sign-in, then back on the same card still pending, nothing applied', async () => {
  const { page, guard, done } = await holdOpen(browser, { onAnswer: askSignIn })
  try {
    let signInUrl: string | undefined
    let waitingWords = ''
    let shown: () => void = () => undefined
    const waiting = new Promise<void>((resolve) => {
      shown = resolve
    })
    await watchPhases(page, (phase, words) => {
      if (phase !== 'waiting') return
      waitingWords = words
      shown()
    })
    await page.route('**/console/sign-in/start**', async (route: Route) => {
      signInUrl = route.request().url()
      await waiting
      await route.fulfill({
        status: 302,
        headers: { location: `${guard.url}?run=run_fake&reconfirm=done` },
      })
    })
    await approveByKeyboard(page)
    await waitPhase(page, 'asked')
    await page.getByRole('button', { name: 'Sign in again' }).focus()
    await page.keyboard.press('Enter')
    await page.waitForURL(/run=run_fake/u)
    await waitPhase(page, 'done')
    assert.match(waitingWords, /^Waiting for sign-in/u)
    assert.ok(signInUrl?.includes(`${SIGN_IN}&return=%2F%3Frun%3Drun_fake`) === true, signInUrl)
    assert.ok(!page.url().includes('reconfirm'), page.url())
    assert.equal(await focusedText(page), TITLE)
    await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
    assert.equal(answerPosts(guard), 1)
  } finally {
    await done()
  }
})

void test('AC-31: a cancelled or failed sign-in leaves the approval open and offers to sign in again', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    await page.goto(`${guard.url}?run=run_fake&reconfirm=failed`)
    await waitPhase(page, 'failed')
    assert.equal(await focusedText(page), TITLE)
    assert.match(
      (await page.getByRole('alert').textContent()) ?? '',
      /did not finish.*still open/su,
    )
    await page.getByRole('button', { name: 'Sign in again' }).waitFor()
    assert.equal(answerPosts(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-31: a sign-in grown too old asks for a fresh one again', async () => {
  const { page, guard, done } = await holdOpen(browser, { onAnswer: askSignIn })
  try {
    await page.goto(`${guard.url}?run=run_fake&reconfirm=done`)
    await waitPhase(page, 'done')
    await approveByKeyboard(page)
    await waitPhase(page, 'expired')
    assert.equal(await phaseOf(page), 'expired')
    assert.match((await page.getByRole('alert').textContent()) ?? '', /too old/u)
  } finally {
    await done()
  }
})

void test('AC-31: a signed-in answer shows who answered and when', async () => {
  const { page, done } = await opened(browser, {
    runs: [{ id: 'run_fake', agent: 'refund', state: 'running', created: '2026-11-06T00:00:00Z' }],
    approvals: [],
    events: [
      started(),
      asked(2),
      custom(3, 'approval.answered', {
        approvalId: pendingRow.id,
        decision: 'approved',
        by: 'sara',
        via: 'console',
        person: 'shop#00u1sara',
        signedInAt: 1793714400000,
        answeredAt: 1793714460000,
      }),
    ],
  })
  try {
    const card = page.locator('[data-card="answered"]')
    await card.waitFor()
    const text = (await card.textContent()) ?? ''
    assert.match(text, /Answered by, signed insara \(shop#00u1sara\)/u)
    assert.match(text, /Answered at2026-11-03 14:01 UTC/u)
    assert.doesNotMatch(text, /not verified/u)
  } finally {
    await done()
  }
})
