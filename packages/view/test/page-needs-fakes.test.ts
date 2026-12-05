import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page, Route } from 'playwright'

import { STEP_UP_WORDS } from '../src/state/stepup/stepup.js'
import { requireFreshBundle } from './bundle-support.js'
import { openShell, sidebarOf } from './console-support.js'
import type { FakeGuard } from './fake-guard.js'
import { heldRow, pendingRow, started } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const CHALLENGE = 'c'.repeat(48)

const stepUpAsked = {
  status: 401,
  body: {
    code: 'step_up_required',
    challenge: { id: CHALLENGE, url: '/console/sign-in/start', expiresAt: '2099-01-01T00:00:00Z' },
  },
}

/** The approval as the guard lists it: what the agent found, what it proposes and what may change. */
const listed = {
  ...pendingRow,
  approvers: ['lead'],
  shows: { customer: 'Ada Lovelace', amount: 140 },
  proposed: { amount: 140 },
  canChange: ['amount'],
  expiresAt: '2099-01-01T00:00:00Z',
}

const answerPosts = (guard: FakeGuard): number =>
  guard.posts.filter(({ url }) => url.startsWith('/api/approvals')).length

/**
 * The runtime's step-up sign-in, played: the sign-in returns to the step-up page at once, which is the console's own
 * page and tells the opener the challenge was confirmed.
 */
const playStepUp = async (page: Page, guard: FakeGuard): Promise<void> => {
  const root = guard.url.replace(/\/$/, '')
  await page.context().route(`${root}/console/**`, async (route: Route) => {
    const { pathname } = new URL(route.request().url())
    if (pathname === '/console/sign-in/start')
      return route.fulfill({
        contentType: 'text/html; charset=utf-8',
        body: `<meta http-equiv="refresh" content="0;url=/console/step-up/done?reconfirm=done&challenge=${CHALLENGE}">`,
      })
    if (pathname === '/console/step-up/done')
      return route.fulfill({ response: await route.fetch({ url: `${root}/` }) })
    if (pathname.startsWith('/console/step-up/challenge/'))
      return route.fulfill({ json: { kind: 'production-change', target: 'the refund' } })
    return route.fallback()
  })
}

/** Needs you on the local fake guard: the run is told as a story, so its events never name the approval. */
const onFakes = async () => {
  const box: { guard?: FakeGuard; tries: number } = { tries: 0 }
  const opened = await openShell(browser, {
    hash: '#needs',
    guard: {
      runs: [heldRow],
      approvals: [listed],
      events: [started()],
      onAnswer: () => {
        box.tries += 1
        if (box.tries === 1) return stepUpAsked
        box.guard?.set({ approvals: [], runs: [{ ...heldRow, state: 'running' }] })
        return { status: 200, body: {} }
      },
    },
  })
  box.guard = opened.guard
  return opened
}

void test('AC-7 AC-8 AC-13: on fakes the answer card shows what was found, what a yes does, and answers through step-up', async () => {
  const { page, guard, done } = await onFakes()
  try {
    await playStepUp(page, guard)
    const answer = page.getByRole('region', {
      name: 'Issue the refund, when order total is over 100?',
    })
    const card = answer.getByRole('region', { name: 'Approval' })
    await card.getByText('Ada Lovelace').waitFor()
    await card.getByText('What will change').waitFor()
    await card.getByRole('textbox', { name: 'Comment, if you want one' }).waitFor()
    await card.getByRole('textbox', { name: 'Change amount' }).waitFor()
    await card.getByRole('button', { name: 'Decline', exact: true, disabled: false }).waitFor()
    await card.getByRole('button', { name: 'Approve', exact: true, disabled: false }).click()
    await page.getByRole('dialog', { name: STEP_UP_WORDS.title }).waitFor()
    await page.getByRole('button', { name: STEP_UP_WORDS.passkey }).click()
    await page.locator('[data-needs-outcome="yes"]').waitFor()
    assert.equal(answerPosts(guard), 2, 'the challenged try, then the one retry naming it')
    assert.match((await page.getByRole('status').textContent()) ?? '', /You said yes/)
    await sidebarOf(page).getByRole('link', { name: 'Needs you', exact: true }).waitFor()
  } finally {
    await done()
  }
})

void test('AC-73: a question whose card has no data yet says it is loading, never an empty card', async () => {
  const { page, done } = await openShell(browser, {
    hash: '#needs',
    guard: { runs: [{ ...heldRow, reason: 'budget', pendingApprovals: 0 }], events: [started()] },
  })
  try {
    const answer = page.getByRole('region', { name: 'A run stopped at its budget' })
    await answer.getByRole('status').filter({ hasText: 'Loading this question.' }).waitFor()
    assert.equal(await answer.locator('[data-card]').count(), 0, 'no empty card is drawn')
    assert.equal(await answer.getByRole('button').count(), 0)
  } finally {
    await done()
  }
})
