import type { Browser, Page } from 'playwright'

import type { Event, Plan } from '@baori/contract'

import { startFakeGuard, type FakeGuard, type FakeOptions } from './fake-guard.js'
import { custom, made, refundPlan, stepRef } from './events-support.js'

export const plan: Plan = refundPlan()

export const asked = (seq: number, approvalId = 'apr_1'): Event =>
  custom(seq, 'approval.requested', {
    approvalId,
    step: { ...stepRef('largeRefund', 'approval'), title: 'x' },
    approvers: ['lead'],
    count: 1,
    shows: { amount: 140 },
    proposed: { amount: 140 },
    canChange: ['amount'],
    expiresAt: Date.now() + 3_600_000,
  })

export const started = (): Event =>
  made(1, { type: 'RUN_STARTED', agent: 'refund', version: '1', mode: 'fakes', threadId: 't' })

export const pendingRow = { id: 'apr_1', runId: 'run_fake', path: 'largeRefund', revision: 1 }

export const heldRow = {
  id: 'run_fake',
  agent: 'refund',
  state: 'waiting',
  created: '2026-11-06T00:00:00Z',
  durationMs: 10,
  spend: null,
  pendingApprovals: 1,
  actor: { kind: 'dev' },
}

export interface Opened {
  readonly page: Page
  readonly guard: FakeGuard
  readonly done: () => Promise<void>
}

const openPage = async (
  browser: Browser,
  options: Partial<FakeOptions>,
  onClock: boolean,
): Promise<Opened> => {
  const guard = await startFakeGuard({ plan, mode: 'live', ...options })
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(10_000)
  await page.addInitScript(() => {
    sessionStorage.setItem('baori.answerer', 'sara')
  })
  if (onClock) await page.clock.install()
  await page.goto(guard.url)
  await page.waitForSelector('.diagram')
  return {
    page,
    guard,
    done: async () => {
      await page.close()
      await guard.close()
    },
  }
}

export const opened = (browser: Browser, options: Partial<FakeOptions> = {}): Promise<Opened> =>
  openPage(browser, options, false)

/** The page on Playwright's clock, paused once the drawing is up, so a story runs only on runFor. */
export const clocked = async (
  browser: Browser,
  options: Partial<FakeOptions> = {},
): Promise<Opened> => {
  const open = await openPage(browser, options, true)
  await open.page.clock.pauseAt(Date.now() + 60_000)
  return open
}

export const answerPosts = (guard: FakeGuard): number =>
  guard.posts.filter(({ url }) => url.startsWith('/api/approvals')).length

export const startedRuns = (guard: FakeGuard): number =>
  guard.posts.filter(({ url }) => url === '/api/runs').length

export const holdOpen = async (
  browser: Browser,
  options: Partial<FakeOptions> = {},
): Promise<Opened> => {
  const open = await opened(browser, {
    approvals: [pendingRow],
    runs: [heldRow],
    events: [started(), asked(2)],
    ...options,
  })
  await open.page.waitForSelector('.approve:not([disabled])')
  return open
}
