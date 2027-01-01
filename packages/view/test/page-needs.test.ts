import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell, sidebarOf } from './console-support.js'
import { custom } from './events-support.js'
import type { FakeGuard } from './fake-guard.js'
import { asked, heldRow, pendingRow, started } from './page-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const needsLink = (page: Page) => sidebarOf(page).locator('[data-destination="needs"]')

const answerPosts = (guard: FakeGuard): number =>
  guard.posts.filter(({ url }) => url.startsWith('/api/approvals')).length

/** The console on #needs with one open approval; a yes empties the guard's list as the real guard does. */
const oneApproval = async (status = 200) => {
  const box: { guard?: FakeGuard } = {}
  const opened = await openShell(browser, {
    hash: '#needs',
    guard: {
      mode: 'live',
      runs: [heldRow],
      approvals: [{ ...pendingRow, approvers: ['lead'] }],
      events: [started(), asked(2)],
      onAnswer: () => {
        if (status !== 200) return { status, body: { error: 'The guard refused the answer.' } }
        box.guard?.set({
          approvals: [],
          runs: [{ ...heldRow, state: 'running', pendingApprovals: 0 }],
        })
        box.guard?.push(
          custom(3, 'approval.answered', { approvalId: 'apr_1', decision: 'approved', by: 'sara' }),
        )
        return { status: 200, body: {} }
      },
    },
  })
  box.guard = opened.guard
  return opened
}

void test('AC-2 AC-4 AC-82: #needs opens Needs you first with its title, sentence and the badge named with its count', async () => {
  const { page, done } = await oneApproval()
  try {
    await page.getByRole('heading', { level: 1, name: 'Needs you' }).waitFor()
    await page.getByText('Answer what your agents wait on: pick a question').waitFor()
    await sidebarOf(page).getByRole('link', { name: 'Needs you 1 waiting' }).waitFor()
    assert.equal(await needsLink(page).getAttribute('aria-current'), 'page')
    assert.equal(await page.locator('[data-said="needs"]').textContent(), '1 waiting for you')
  } finally {
    await done()
  }
})

void test('AC-7 AC-11 AC-15 AC-16 AC-17: answering yes shows the outcome, focus moves there, the badge drops and Watch opens the run', async () => {
  const { page, guard, done } = await oneApproval()
  try {
    await page.getByRole('list', { name: 'Waiting for you' }).getByRole('button').click()
    await page
      .getByRole('heading', { level: 2, name: 'Issue the refund, when order total is over 100?' })
      .waitFor()
    const approve = page.getByRole('button', { name: 'Approve', exact: true, disabled: false })
    await approve.evaluate((button: HTMLButtonElement) => {
      button.click()
      button.click()
    })
    await page.locator('[data-needs-outcome="yes"]').waitFor()
    assert.equal(answerPosts(guard), 1)
    assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('role')), 'status')
    assert.match((await page.getByRole('status').textContent()) ?? '', /You said yes/)
    await sidebarOf(page).getByRole('link', { name: 'Needs you', exact: true }).waitFor()
    await page.locator('[data-needs-empty="yes"]').waitFor()
    assert.equal(await page.getByRole('button', { name: 'Next question' }).count(), 0)
    await page.getByRole('link', { name: 'Watch it in the living view' }).click()
    await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
    assert.equal(new URL(page.url()).hash, '#living-view')
  } finally {
    await done()
  }
})

void test('AC-14: a guard refusal keeps the item and the badge', async () => {
  const { page, guard, done } = await oneApproval(409)
  try {
    await page.getByRole('list', { name: 'Waiting for you' }).getByRole('button').click()
    await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).click()
    await page.waitForFunction(() => document.querySelector('[data-refused]') !== null)
    assert.equal(answerPosts(guard), 1)
    assert.equal(await page.locator('[data-needs-outcome="yes"]').count(), 0)
    await sidebarOf(page).getByRole('link', { name: 'Needs you 1 waiting' }).waitFor()
  } finally {
    await done()
  }
})

void test('AC-12: an item answered elsewhere is dropped with one plain sentence, never shown as done', async () => {
  const { page, guard, done } = await oneApproval()
  try {
    await page.getByRole('list', { name: 'Waiting for you' }).getByRole('button').click()
    await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
    guard.set({ approvals: [], runs: [{ ...heldRow, pendingApprovals: 0 }] })
    await page.getByText('This question is no longer open').waitFor()
    assert.equal(answerPosts(guard), 0)
    assert.equal(await page.getByText('You said yes').count(), 0)
  } finally {
    await done()
  }
})

for (const colorScheme of ['light', 'dark'] as const) {
  void test(`AC-15 AC-59: with nothing waiting the napping Bao shows with one sentence, and axe passes (${colorScheme})`, async () => {
    const { page, done } = await openShell(browser, { hash: '#needs', colorScheme })
    try {
      await page.locator('[data-needs-empty="yes"]').waitFor()
      assert.equal(await page.locator('[data-bao="nap"]').count(), 1)
      await page.getByText('Nothing waits for you.').waitFor()
      assert.deepEqual(await axeViolations(page), [])
    } finally {
      await done()
    }
  })
}

void test('AC-7 FR-3: the first open item is selected on arrival, its plain question and two buttons shown', async () => {
  const { page, guard, done } = await oneApproval()
  try {
    await page
      .getByRole('heading', { level: 2, name: 'Issue the refund, when order total is over 100?' })
      .waitFor()
    const item = page.getByRole('list', { name: 'Waiting for you' }).getByRole('button')
    assert.equal(await item.getAttribute('aria-pressed'), 'true')
    assert.match((await item.textContent()) ?? '', /Refund agent · step 9 of 16/)
    assert.doesNotMatch((await item.textContent()) ?? '', /largeRefund|APPROVAL/)
    await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
    await page.getByRole('button', { name: 'Decline', exact: true }).waitFor()
    assert.equal(answerPosts(guard), 0)
  } finally {
    await done()
  }
})

const stepUpAsked = {
  status: 401,
  body: {
    code: 'step_up_required',
    challenge: {
      id: 'b'.repeat(48),
      url: '/console/sign-in/start',
      expiresAt: '2099-01-01T00:00:00Z',
    },
  },
}

void test('AC-13: cancelling step-up on a high-risk yes keeps the item selected, sends nothing and frees the buttons', async () => {
  const { page, guard, done } = await openShell(browser, {
    hash: '#needs',
    guard: {
      mode: 'live',
      runs: [heldRow],
      approvals: [{ ...pendingRow, approvers: ['lead'] }],
      events: [started(), asked(2)],
      onAnswer: () => stepUpAsked,
    },
  })
  try {
    const item = page.getByRole('list', { name: 'Waiting for you' }).getByRole('button')
    await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).click()
    const prompt = page.getByRole('dialog', { name: 'Confirm it is you' })
    await prompt.getByRole('button', { name: 'Cancel' }).click()
    await prompt.waitFor({ state: 'detached' })
    assert.equal(await item.getAttribute('aria-pressed'), 'true')
    assert.equal(await page.locator('[data-needs-outcome="yes"]').count(), 0)
    assert.equal(
      answerPosts(guard),
      1,
      'only the challenged try reached the guard; no answer was taken',
    )
    await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
    await page.getByRole('button', { name: 'Decline', exact: true, disabled: false }).waitFor()
    await sidebarOf(page).getByRole('link', { name: 'Needs you 1 waiting' }).waitFor()
  } finally {
    await done()
  }
})

void test('AC-5: a run whose version is gone says why on Needs you and has nothing to answer', async () => {
  const why = 'The version this run started on is gone.'
  const { page, done } = await openShell(browser, {
    hash: '#needs',
    guard: {
      mode: 'live',
      runs: [{ ...heldRow, state: 'parked', pendingApprovals: 0, reason: 'version-unavailable' }],
      events: [
        started(),
        custom(2, 'run.parked', { reason: 'version-unavailable', sentence: why }),
      ],
    },
  })
  try {
    const answer = page.locator('[data-needs-answer="version"]')
    await answer.locator('[data-need-why]').getByText(why).waitFor()
    assert.match(await answer.innerText(), /There is nothing to answer/)
    assert.equal(await answer.locator('button').count(), 0)
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})
