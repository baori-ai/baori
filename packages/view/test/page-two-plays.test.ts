import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { custom, made, stepRef } from './events-support.js'
import type { FakeGuard } from './fake-guard.js'
import {
  answerPosts,
  asked,
  heldRow,
  holdOpen,
  opened,
  pendingRow,
  started,
  startedRuns,
  pickRun,
} from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const finishFirst = (guard: FakeGuard): void => {
  guard.push(custom(3, 'approval.answered', { approvalId: 'apr_1', decision: 'approved' }))
  guard.push(made(4, { type: 'RUN_FINISHED', outcome: 'success', result: {} }))
  guard.set({ approvals: [], runs: [{ ...heldRow, state: 'completed', pendingApprovals: 0 }] })
}

const playSecond = async (page: Page, guard: FakeGuard): Promise<void> => {
  guard.script([started(), asked(2, 'apr_2')], {
    approvals: [{ ...pendingRow, id: 'apr_2', runId: 'run_two' }],
  })
  await page.getByRole('button', { name: 'Play', exact: true }).click()
  await page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
}

const twoPlays = async (typed?: string): Promise<readonly string[]> => {
  const { page, guard, done } = await holdOpen(browser, {
    onStart: () => ({ status: 202, body: { runId: 'run_two' } }),
  })
  try {
    if (typed !== undefined) await page.getByLabel('Change amount').fill(typed)
    await page.getByRole('button', { name: 'Approve', exact: true }).click()
    await page.waitForFunction(() => document.querySelector('.approve') !== null)
    finishFirst(guard)
    await page.waitForFunction(() => document.querySelector('[data-card="approval"]') === null)
    await playSecond(page, guard)
    if (typed !== undefined) await page.getByLabel('Change amount').fill(typed)
    const landed = page.waitForResponse((response) =>
      response.url().endsWith('/api/approvals/apr_2'),
    )
    await page.getByRole('button', { name: 'Approve', exact: true }).click()
    await landed
    return guard.posts.filter(({ url }) => url.startsWith('/api/approvals')).map(({ url }) => url)
  } finally {
    await done()
  }
}

void test('AC-24: a second play approving the same changed amount sends its own answer', async () => {
  assert.deepEqual(await twoPlays('120'), ['/api/approvals/apr_1', '/api/approvals/apr_2'])
})

void test('AC-24: a second play approving as proposed sends its own answer', async () => {
  assert.deepEqual(await twoPlays(), ['/api/approvals/apr_1', '/api/approvals/apr_2'])
})

void test('AC-24: Approve works again after the guard gave no answer', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    await page.route('**/api/approvals/apr_1', (route) => route.abort())
    await page.getByRole('button', { name: 'Approve', exact: true }).click()
    await page.locator('[data-refused]').waitFor()
    assert.equal(answerPosts(guard), 0)
    await page.unroute('**/api/approvals/apr_1')
    const landed = page.waitForResponse((response) => response.url().endsWith('/apr_1'))
    await page.getByRole('button', { name: 'Approve', exact: true }).click()
    await landed
    assert.equal(answerPosts(guard), 1)
  } finally {
    await done()
  }
})

void test('FR-48: Play from a replay leaves it and starts one run', async () => {
  const { page, guard, done } = await opened(browser, {
    runs: [{ ...heldRow, state: 'completed', pendingApprovals: 0 }],
    onStart: () => ({ status: 202, body: { runId: 'run_two' } }),
  })
  try {
    await pickRun(page, 'run_fake')
    await page.locator('text=Replay of a stored run').waitFor()
    await page.getByRole('button', { name: 'Play a new sample', exact: true }).click()
    await page.waitForFunction(() => !document.body.textContent.includes('Replay of a stored run'))
    assert.equal(startedRuns(guard), 1)
  } finally {
    await done()
  }
})

void test('FR-46: a double press on a parked card sends one settlement and shows no refusal', async () => {
  const parked = {
    runId: 'run_fake',
    step: 'refund',
    tool: 'issue-refund',
    operationId: 'op1',
    unknown: 'whether issue-refund took effect',
  }
  const replies = [
    { status: 200, body: {} },
    { status: 409, body: { error: 'the operation already has its answer' } },
  ]
  const { page, guard, done } = await opened(browser, {
    runs: [{ ...heldRow, state: 'parked', pendingApprovals: 0 }],
    parked: [parked],
    events: [
      started(),
      custom(2, 'run.parked', {
        step: stepRef('refund'),
        operationId: 'op1',
        reason: 'unknown-write',
        sentence: 'no answer',
      }),
    ],
    onSettle: () => replies.shift() ?? { status: 500, body: {} },
  })
  try {
    await page.locator('[data-card="parked"]').waitFor()
    const answered = page.waitForResponse((response) => response.url().endsWith('/run_fake'))
    await page.evaluate(() => {
      const button = document.querySelector<HTMLButtonElement>('.settle')
      button?.click()
      button?.click()
    })
    await answered
    await page.waitForFunction(
      () => document.querySelector<HTMLButtonElement>('.settle')?.disabled === false,
    )
    assert.equal(guard.posts.filter(({ url }) => url === '/api/parked/run_fake').length, 1)
    assert.equal(await page.locator('[data-refused]').count(), 0)
  } finally {
    await done()
  }
})

void test('AC-54, AC-5: a comment goes with the answer and a blank one is not sent, even when the guard answers before the click returns', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    await page.getByLabel('Comment, if you want one').fill('  The customer called. ')
    await Promise.all([
      page.waitForResponse((response) => response.url().endsWith('/apr_1')),
      page.getByRole('button', { name: 'Approve', exact: true }).click(),
    ])
    const body = guard.posts[0]?.body as { comment?: string }
    assert.equal(body.comment, 'The customer called.')
  } finally {
    await done()
  }
  const blank = await holdOpen(browser)
  try {
    await Promise.all([
      blank.page.waitForResponse((response) => response.url().endsWith('/apr_1')),
      blank.page.getByRole('button', { name: 'Approve', exact: true }).click(),
    ])
    assert.equal('comment' in (blank.guard.posts[0]?.body ?? {}), false)
  } finally {
    await blank.done()
  }
})

void test('AC-54: a comment shows in the record as inert text', async () => {
  const hostile = '<img src=x onerror="document.title=1"><b>bold</b>'
  const { page, guard, done } = await holdOpen(browser)
  try {
    guard.push(
      custom(3, 'approval.answered', {
        approvalId: 'apr_1',
        decision: 'approved',
        by: 'local developer',
        comment: hostile,
      }),
    )
    await page.locator('[data-card="answered"]').waitFor()
    const card = page.locator('[data-card="answered"]')
    assert.match((await card.textContent()) ?? '', /<b>bold<\/b>/)
    assert.equal(await card.locator('img, b').count(), 0)
  } finally {
    await done()
  }
})
