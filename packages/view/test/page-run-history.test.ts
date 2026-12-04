import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { refundEvents } from './events-support.js'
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

const doneRow = {
  ...heldRow,
  id: 'run_done',
  state: 'completed',
  pendingApprovals: 0,
  created: '2026-11-07T00:00:00Z',
}

const asked: URLSearchParams[] = []

const history = (more: Parameters<typeof openShell>[1] = {}) =>
  openShell(browser, {
    hash: '#runs',
    ...more,
    guard: {
      runs: [heldRow, doneRow],
      approvals: [pendingRow],
      events: refundEvents(),
      search: (query) => {
        asked.push(query)
        return { runs: [] }
      },
      ...more.guard,
    },
  })

const rowOf = (page: Page, run: string) =>
  page.locator('[data-page="runs"]').locator(`[data-run="${run}"]`)

const runsList = (page: Page, name: string) => page.getByRole('region', { name })

void test('AC-2 AC-18 AC-82: #runs opens Run history with the runs that need you on top', async () => {
  const { page, done } = await history()
  try {
    await page.getByRole('heading', { level: 1, name: 'Run history' }).waitFor()
    await page.getByText('Find a run and open it').waitFor()
    await runsList(page, 'Needs you · 1').locator('[data-run="run_fake"]').waitFor()
    await runsList(page, 'All runs').locator('[data-run="run_done"]').waitFor()
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})

void test('AC-18: agent, status chip and time reach the guard run search as encoded query values', async () => {
  asked.length = 0
  const { page, done } = await history()
  try {
    await page.getByRole('heading', { level: 1, name: 'Run history' }).waitFor()
    await page.getByRole('search', { name: 'Find runs' }).getByLabel('Agent').selectOption('refund')
    await page
      .getByRole('group', { name: 'Status' })
      .getByRole('button', { name: /^Failed \d+$/ })
      .click()
    await page.getByLabel('Time').selectOption('week')
    await page.getByText('No loaded run matches').waitFor()
    const last = asked.at(-1)
    assert.ok(last !== undefined)
    assert.equal(last.get('agent'), 'refund')
    assert.equal(last.get('status'), 'failed')
    assert.match(last.get('from') ?? '', /^\d{4}-\d{2}-\d{2}T00:00:00\.000Z$/)
  } finally {
    await done()
  }
})

void test('AC-19 AC-22: the search box filters only the loaded rows, and no match offers Clear filters', async () => {
  asked.length = 0
  const { page, done } = await history()
  try {
    const box = page.getByRole('searchbox', { name: 'Search runs' })
    await box.fill('run_done')
    assert.equal(await rowOf(page, 'run_fake').count(), 0)
    await rowOf(page, 'run_done').waitFor()
    await box.fill('nothing here')
    await page.getByText('No loaded run matches').waitFor()
    await page.getByRole('button', { name: 'Clear filters' }).click()
    await rowOf(page, 'run_fake').waitFor()
    assert.equal(asked.length, 0)
  } finally {
    await done()
  }
})

void test('AC-20 AC-21 AC-23 AC-27: a drawer reads the events once, Replay selects the run in the title bar, Back returns', async () => {
  const { page, guard, done } = await history()
  try {
    await rowOf(page, 'run_done').click()
    const drawer = page.getByRole('complementary', { name: 'Run run_done' })
    await drawer.getByRole('list', { name: 'Steps' }).waitFor()
    assert.ok((await drawer.locator('[data-square]').count()) > 0)
    const reads = guard.streams.length
    await drawer.getByRole('button', { name: 'Close' }).click()
    await rowOf(page, 'run_done').click()
    await drawer.getByRole('list', { name: 'Steps' }).waitFor()
    assert.equal(guard.streams.length, reads)
    await drawer.getByRole('button', { name: 'Replay in the living view' }).click()
    await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
    assert.equal(await page.getByLabel('Run', { exact: true }).inputValue(), 'run_done')
    await page.goBack()
    await page.getByRole('heading', { level: 1, name: 'Run history' }).waitFor()
    await page.getByRole('complementary', { name: 'Run run_done' }).waitFor()
  } finally {
    await done()
  }
})

void test('AC-22: with no runs Run history says so in one sentence', async () => {
  const { page, done } = await history({ guard: { runs: [], approvals: [] } })
  try {
    await page.getByText('No runs yet.').waitFor()
  } finally {
    await done()
  }
})

void test('AC-25 AC-23: the Living view has no rail; agent and run are labelled choices in its title bar', async () => {
  const { page, done } = await history({ hash: '#living-view' })
  try {
    await page.getByRole('group', { name: 'The living diagram of this agent' }).waitFor()
    assert.equal(await page.getByRole('navigation', { name: 'Agents and runs' }).count(), 0)
    const header = page.locator('[data-header="yes"]')
    await header.getByLabel('Agent').waitFor()
    await header.getByLabel('Run', { exact: true }).waitFor()
    assert.equal(await page.locator('[data-learned]').count(), 0)
  } finally {
    await done()
  }
})

const queuedRow = { ...doneRow, id: 'run_queued', state: 'queued', created: '2026-11-08T00:00:00Z' }

for (const width of [1440, 390]) {
  void test(`AC-57: the longest status chip stays in its column, clear of the run's words (${String(width)})`, async () => {
    const { page, done } = await history({ width, guard: { runs: [heldRow, doneRow, queuedRow] } })
    try {
      const row = rowOf(page, 'run_queued')
      const chip = row.locator('[data-tone="queued"]')
      await chip.getByText('Queued for later').waitFor()
      const words = row.getByText(/^Pause is in force/)
      const [chipBox, wordsBox] = await Promise.all([chip.boundingBox(), words.boundingBox()])
      assert.ok(chipBox !== null && wordsBox !== null)
      assert.ok(wordsBox.width > 0, 'the words keep room to show')
      assert.ok(chipBox.x + chipBox.width <= wordsBox.x, 'the chip ends before the words begin')
      const finished = await rowOf(page, 'run_done')
        .getByText('It finished every step.')
        .boundingBox()
      assert.ok(finished !== null)
      assert.equal(wordsBox.x, finished.x, 'every row lines its words up in one column')
    } finally {
      await done()
    }
  })
}
