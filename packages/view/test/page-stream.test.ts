import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { custom, made, refundEvents, stepRef } from './events-support.js'
import {
  asked,
  clocked,
  heldRow,
  holdOpen,
  opened,
  pendingRow,
  plan,
  started,
  startedRuns,
} from './page-support.js'
import { playStory } from './story-page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const HOSTILE = '<img src=x onerror="globalThis.hacked=1"><script>globalThis.hacked=1</script>'

void test('AC-27: hostile strings stay inert text and no run data lands in storage, the URL or the console', async () => {
  const { page, guard, done } = await holdOpen(browser, {
    events: [
      started(),
      custom(2, 'approval.requested', {
        approvalId: 'apr_1',
        step: stepRef('largeRefund', 'approval'),
        shows: { note: HOSTILE },
        proposed: { note: HOSTILE },
        canChange: ['note'],
      }),
    ],
  })
  const logged: string[] = []
  page.on('console', (message) => logged.push(message.text()))
  try {
    guard.push(
      made(3, {
        type: 'STEP_FINISHED',
        stepName: 'x',
        step: stepRef('x'),
        status: 'failed',
        error: HOSTILE,
        input: HOSTILE,
      }),
    )
    await page.waitForSelector('.panel')
    assert.equal(await page.locator('.panel img, .main img').count(), 0)
    assert.equal(await page.evaluate(() => (globalThis as { hacked?: number }).hacked), undefined)
    assert.match((await page.textContent('.panel')) ?? '', /<script>/)
    assert.deepEqual(
      await page.evaluate(() => [localStorage.length, Object.keys(sessionStorage)]),
      [0, ['baori.answerer']],
    )
    assert.ok(!page.url().includes('note'))
    assert.ok(logged.every((line) => !line.includes('hacked')))
  } finally {
    await done()
  }
})

void test('AC-28: a dropped stream stops the clock and the pulse, says so once, and resumes from the last event', async () => {
  const { page, guard, done } = await opened(browser, {
    events: [
      started(),
      made(2, { type: 'STEP_STARTED', stepName: 'type', step: stepRef('type', 'ai') }),
    ],
    runs: [{ ...heldRow, state: 'running', pendingApprovals: 0 }],
  })
  try {
    await page.waitForSelector('.pulse', { state: 'attached' })
    guard.drop()
    await page.waitForSelector('.notice')
    assert.match((await page.textContent('.main')) ?? '', /The stream of this run dropped/)
    assert.equal(await page.locator('.pulse').count(), 0)
    await page.waitForFunction(
      () => document.querySelector('.main')?.textContent.includes('dropped') === false,
    )
    assert.equal(guard.streams.at(-1), '?from=3')
    guard.push(
      made(3, {
        type: 'STEP_FINISHED',
        stepName: 'type',
        step: stepRef('type', 'ai'),
        status: 'done',
      }),
    )
    await page.waitForSelector('[data-step="type"][data-status="done"]')
    const starts = await page.textContent('[data-counter="steps"]')
    assert.match(starts ?? '', /^1 of /)
  } finally {
    await done()
  }
})

void test('AC-29: a reload with a held run rebuilds the same state, the card is reachable and no run starts', async () => {
  const { page, guard, done } = await holdOpen(browser)
  try {
    await page.fill('#change-amount', '100')
    await page.reload()
    await page.waitForSelector('[data-card="approval"]')
    assert.equal(
      await page.locator('[data-step="largeRefund"]').getAttribute('data-status'),
      'idle',
    )
    assert.equal(startedRuns(guard), 0)
    assert.equal(await page.inputValue('#change-amount'), '140')
  } finally {
    await done()
  }
})

const shortRun = () => {
  const events = refundEvents()
  return [events[0], events[1], events[3], events[58]].flatMap((event, at) =>
    event === undefined ? [] : [{ ...event, seq: at + 1 }],
  )
}

const finishedRow = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

void test('AC-30: a finished run replays with no new run, labelled, with final state equal to the live one', async () => {
  const { page, guard, done } = await clocked(browser, { runs: [finishedRow], events: shortRun() })
  try {
    assert.match((await page.textContent('[data-run="run_done"]')) ?? '', /dev key/)
    await page.click('[data-run="run_done"]')
    await page.waitForSelector('text=Replay of a stored run')
    await page.waitForSelector('[data-caption]:not(:empty)')
    await playStory(page)
    await page.clock.runFor(30_000)
    await page.waitForSelector('[data-step="type"][data-status="done"]')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-30: choosing another run cancels the replay timers, and a pending run opens its live card at once', async () => {
  const { page, guard, done } = await opened(browser, {
    runs: [finishedRow],
    events: [...shortRun().slice(0, 3), asked(4)],
  })
  try {
    await page.click('[data-run="run_done"]')
    await page.waitForSelector('text=Replay of a stored run')
    guard.set({ runs: [finishedRow, heldRow], approvals: [pendingRow] })
    await page.waitForSelector('[data-run="run_fake"]')
    await page.click('[data-run="run_fake"]')
    await page.waitForFunction(
      () => document.querySelector('.main')?.textContent.includes('Replay of') === false,
    )
    await page.waitForSelector('[data-card="approval"]')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

void test('AC-32: on a parked run one press sends one settlement, a repeat shows the guard sentence, and the plan is the one the run started on', async () => {
  const parked = {
    runId: 'run_fake',
    step: 'refund',
    tool: 'issue-refund',
    operationId: 'op1',
    unknown: 'whether issue-refund took effect: it was sent and no answer came back',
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
        reason: 'no answer came back',
      }),
    ],
    onSettle: () => replies.shift() ?? { status: 500, body: {} },
  })
  try {
    await page.waitForSelector('[data-card="parked"]')
    const posts = () => guard.posts.filter(({ url }) => url === '/api/parked/run_fake')
    await Promise.all([
      page.waitForResponse((response) => response.url().endsWith('/api/parked/run_fake')),
      page.click('text=It happened'),
    ])
    assert.deepEqual(posts()[0]?.body, {
      operationId: 'op1',
      happened: true,
      by: 'local developer',
    })
    await page.click('text=It did not happen')
    await page.waitForSelector('[data-refused]')
    assert.equal(await page.textContent('[data-refused]'), 'the operation already has its answer')
    assert.equal(plan.agent, 'refund')
  } finally {
    await done()
  }
})
