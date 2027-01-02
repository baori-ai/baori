import { randomUUID } from 'node:crypto'
import { copyFileSync, mkdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'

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

/** The zone every one of these pages stands in, so a time reads the same on each computer. */
const PAGE_ZONE = 'Europe/Amsterdam'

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

/** Where a failed page test leaves its Playwright trace: git-ignored, and filled only from fixture data. */
export const TRACES = join(import.meta.dirname, '..', 'test-results', 'traces')

const traced: string[] = []

const traceName = (name: string): string =>
  `${name.replace(/[^\w-]+/gu, '-').slice(0, 80)}-${randomUUID().slice(0, 8)}.zip`

/**
 * Keeps the traces of the pages a test closed when the test failed, and drops them when it passed (RL-5cf5). The
 * node:test runner tells the outcome only after the test body, so each page's done() stops its trace to a scratch
 * file and this decides once the outcome is known.
 */
export const settleTraces = (name: string, passed: boolean): readonly string[] => {
  const kept: string[] = []
  for (const path of traced.splice(0)) {
    if (passed) {
      rmSync(path, { force: true })
      continue
    }
    mkdirSync(TRACES, { recursive: true })
    const to = join(TRACES, traceName(name))
    copyFileSync(path, to)
    rmSync(path, { force: true })
    kept.push(to)
  }
  return kept
}

afterEach((context) => {
  settleTraces(context.name, 'passed' in context ? context.passed : false)
})

const openPage = async (
  browser: Browser,
  options: Partial<FakeOptions>,
  onClock: boolean,
): Promise<Opened> => {
  const guard = await startFakeGuard({ plan, mode: 'live', ...options })
  const page = await browser.newPage({
    viewport: { width: 1440, height: 900 },
    timezoneId: PAGE_ZONE,
  })
  page.setDefaultTimeout(10_000)
  await page.context().tracing.start({ screenshots: true, snapshots: true })
  await page.addInitScript(() => {
    sessionStorage.setItem('baori.answerer', 'sara')
  })
  if (onClock) await page.clock.install()
  await page.goto(guard.url)
  await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
  return {
    page,
    guard,
    done: async () => {
      const path = join(tmpdir(), `baori-trace-${randomUUID()}.zip`)
      await page.context().tracing.stop({ path })
      traced.push(path)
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
  await open.page.getByRole('button', { name: 'Approve', exact: true, disabled: false }).waitFor()
  return open
}

/** A run's choice in the title bar's run picker, present once the run is listed. */
export const runOption = (page: Page, run: string): Locator =>
  page.locator(`[data-picker="yes"] option[data-run="${run}"]`)

/** Chooses a run in the title bar's run picker, as a person picks it from the list. */
export const pickRun = async (page: Page, run: string): Promise<void> => {
  await runOption(page, run).waitFor({ state: 'attached' })
  const choice = page.locator('[data-picker="yes"]').getByLabel('Run', { exact: true })
  await choice.focus()
  await choice.selectOption(run)
}

/** Waits until the title bar's run picker lists a run in this state. */
export const runInState = (page: Page, state: string): Promise<void> =>
  page.locator(`[data-picker="yes"] option[data-state="${state}"]`).waitFor({ state: 'attached' })

export const MARKUP = '<img src=x onerror=alert(1)>'

/** The refund plan with markup in an approval's title and condition label. */
export const markupPlan = (): Plan => {
  const plan = refundPlan()
  const steps = plan.steps.map((step) =>
    step.id === 'largeRefund' && step.condition !== undefined
      ? { ...step, title: MARKUP, condition: { ...step.condition, label: MARKUP } }
      : step,
  ) as Plan['steps']
  return { ...plan, steps }
}
