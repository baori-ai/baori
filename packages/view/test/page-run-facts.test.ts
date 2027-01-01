import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'
import { expect } from 'playwright/test'

import type { Event } from '@baori/contract'

import { requireFreshBundle } from './bundle-support.js'
import { openShell, type ShellOptions } from './console-support.js'
import { custom, refundEvents } from './events-support.js'
import { heldRow, pickRun } from './page-support.js'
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

const history = ({ hash = '#runs', guard, ...more }: ShellOptions) =>
  openShell(browser, { ...more, hash, guard: { approvals: [], events: refundEvents(), ...guard } })

const rowOf = (page: Page, run: string) =>
  page.locator('[data-page="runs"]').locator(`[data-run="${run}"]`)

const ann = { kind: 'user', name: 'google#ann' }
const early = { ...doneRow, id: 'run_ann', created: '2026-11-07T01:30:00+02:00', actor: ann }
const nobody = { ...doneRow, id: 'run_nobody', created: '', actor: undefined }
const found = {
  id: 'run_found',
  agent: 'refund',
  state: 'failed',
  created: '2026-11-05T09:05:00Z',
  actor: { kind: 'system', name: 'schedule:refund' },
  cost: { amount: 0, tokens: 0, called: false },
}

const factsOf = async (place: Locator): Promise<readonly (string | null)[]> => [
  await place.locator('[data-run-started]').textContent(),
  await place.locator('[data-run-actor]').textContent(),
]

void test('AC-23: a run reads one time in the zone of the viewer and the same Started by in the table and its drawer', async () => {
  const { page, done } = await history({
    zone: 'Europe/Amsterdam',
    guard: { runs: [early, nobody], search: () => ({ runs: [found] }) },
  })
  try {
    const seen = async (run: string): Promise<readonly (string | null)[]> => {
      await rowOf(page, run).click()
      const drawer = page.getByRole('complementary', { name: `Run ${run}` })
      await drawer.getByText('Started', { exact: true }).waitFor()
      await drawer.getByText('Started by', { exact: true }).waitFor()
      const facts = await factsOf(rowOf(page, run))
      assert.deepEqual(await factsOf(drawer), facts)
      return facts
    }
    const heads = page.getByRole('region', { name: 'All runs' })
    await heads.getByText('Started', { exact: true }).waitFor()
    await heads.getByText('Started by', { exact: true }).waitFor()
    assert.deepEqual(await seen('run_ann'), ['2026-11-07 00:30 CET', 'google#ann'])
    assert.deepEqual(await seen('run_nobody'), ['not recorded', 'not recorded'])
    assert.deepEqual(await axeViolations(page), [])
    await page
      .getByRole('group', { name: 'Status' })
      .getByRole('button', { name: /^Failed \d+$/ })
      .click()
    assert.deepEqual(await seen('run_found'), ['2026-11-05 10:05 CET', 'schedule:refund'])
  } finally {
    await done()
  }
})

const winter = '2026-12-30 10:34 CET'
const listed = {
  ...doneRow,
  id: 'run_found',
  state: 'failed',
  created: '2026-12-30T10:34:11+01:00',
}
const searched = { ...found, created: '2026-12-30T09:34:11Z' }

const failedOnly = (page: Page): Promise<void> =>
  page
    .getByRole('group', { name: 'Status' })
    .getByRole('button', { name: /^Failed \d+$/ })
    .click()

/** The start time of one run where the page shows it: its row, its open drawer and its choice in the run picker. */
const startsOf = async (page: Page, run: string): Promise<readonly (string | null)[]> => [
  await rowOf(page, run).locator('[data-run-started]').textContent(),
  await page.locator(`[data-drawer="${run}"] [data-run-started]`).textContent(),
  (await page.locator(`[data-picker="yes"] option[data-run="${run}"]`).textContent())?.split(
    ' · ',
  )[2] ?? null,
]

void test('AC-23: the table, the drawer and the run picker show one start time with its zone, with and without a status filter, and Today asks from the midnight of the viewer', async () => {
  const asked: (string | null)[] = []
  const { page, done } = await history({
    zone: 'Europe/Amsterdam',
    now: '2026-12-30T12:00:00Z',
    guard: {
      runs: [listed],
      search: (query) => {
        asked.push(query.get('from'))
        return { runs: [searched] }
      },
    },
  })
  try {
    await rowOf(page, 'run_found').click()
    await page.locator('[data-drawer="run_found"]').waitFor()
    assert.deepEqual(await startsOf(page, 'run_found'), [winter, winter, winter])
    await failedOnly(page)
    await expect.poll(() => asked.length).toBeGreaterThan(0)
    await rowOf(page, 'run_found').click()
    await page.locator('[data-drawer="run_found"]').waitFor()
    assert.deepEqual(await startsOf(page, 'run_found'), [winter, winter, winter])
    await page.getByLabel('Time', { exact: true }).selectOption('today')
    await expect.poll(() => asked.at(-1)).toBe('2026-12-29T23:00:00.000Z')
  } finally {
    await done()
  }
})

interface Drawn {
  readonly cut: boolean
  readonly added: string
  readonly lines: readonly number[]
}

/** How a start time is drawn: cut off or not, what a style adds after it, and the lines each of its parts takes. */
const drawnOf = (place: Locator): Promise<Drawn> =>
  place.evaluate((node) => ({
    cut: node.scrollWidth > node.clientWidth || getComputedStyle(node).textOverflow === 'ellipsis',
    added: getComputedStyle(node, '::after').content,
    lines: [...node.querySelectorAll('.start-part')].map((part) => part.getClientRects().length),
  }))

for (const width of [1440, 1024, 390])
  void test(`AC-24: at ${String(width)} pixels a start keeps its long zone name whole and the page does not scroll sideways`, async () => {
    const { page, done } = await history({
      zone: 'Asia/Kolkata',
      width,
      guard: { runs: [listed] },
    })
    try {
      await rowOf(page, 'run_found').click()
      const drawer = page.locator('[data-drawer="run_found"]')
      await drawer.getByText('Started', { exact: true }).waitFor()
      if (width > 640)
        await page
          .getByRole('region', { name: 'All runs' })
          .getByText('Started', { exact: true })
          .waitFor()
      for (const place of [rowOf(page, 'run_found'), drawer]) {
        const start = place.locator('[data-run-started]')
        assert.equal(await start.textContent(), '2026-12-30 15:04 GMT+5:30')
        assert.deepEqual(await drawnOf(start), { cut: false, added: 'none', lines: [1, 1] })
      }
      assert.equal(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
        true,
      )
    } finally {
      await done()
    }
  })

const SINCE = [
  ['midnight UTC', '2026-12-30T00:00:00.000Z', 'Since 2026-12-30 01:00 CET'],
  ['the midnight of another zone', '2026-12-30T05:00:00.000Z', 'Since 2026-12-30 06:00 CET'],
  ['the midnight of yesterday', '2026-12-28T23:00:00.000Z', 'Since 2026-12-29 00:00 CET'],
  ['the midnight of today', '2026-12-29T23:00:00.000Z', 'Today'],
] as const

for (const [name, from, words] of SINCE)
  void test(`AC-143: a page address that starts at ${name} shows ${words} in the Time box`, async () => {
    const { page, done } = await history({
      zone: 'Europe/Amsterdam',
      now: '2026-12-30T12:00:00Z',
      path: `/?from=${encodeURIComponent(from)}`,
      guard: { runs: [listed], search: () => ({ runs: [searched] }) },
    })
    try {
      const shown = page.getByLabel('Time', { exact: true }).locator('option:checked')
      await expect(shown).toHaveText(words)
    } finally {
      await done()
    }
  })

const noCall = { amount: 0, tokens: 0, called: false }
const realCall = { amount: 0.2, currency: 'EUR', tokens: 40, called: true }

void test('AC-27: Save the story is offered for a run on fakes and not for one that called a real model', async () => {
  const { page, done } = await history({
    hash: '#living-view',
    guard: {
      mode: 'fakes',
      runs: [
        { ...doneRow, id: 'run_real', cost: realCall },
        { ...doneRow, id: 'run_fakes', cost: noCall },
      ],
    },
  })
  try {
    const save = page.getByRole('button', { name: 'Save the story', exact: true })
    await pickRun(page, 'run_fakes')
    await save.waitFor()
    await pickRun(page, 'run_real')
    await save.waitFor({ state: 'detached' })
    await page.getByRole('region', { name: 'Story player' }).waitFor()
    await pickRun(page, 'run_fakes')
    await save.waitFor()
  } finally {
    await done()
  }
})

const attempted = refundEvents().map((event, at): Event =>
  at === 1 ? custom(event.seq ?? at, 'model.attempt', { step: { path: 'type' } }) : event,
)

void test('AC-27: a run whose own events name a real model call is refused in one sentence and nothing is saved', async () => {
  const { page, done } = await history({
    hash: '#living-view',
    guard: { mode: 'fakes', runs: [doneRow], events: attempted },
  })
  try {
    let saved = 0
    page.on('download', () => {
      saved += 1
    })
    await pickRun(page, 'run_done')
    await page.getByRole('button', { name: 'Save the story', exact: true }).click()
    await page
      .getByText(
        'This run called a real model, so it is not saved as a story. Run it on fakes to save one.',
      )
      .waitFor()
    assert.equal(saved, 0)
  } finally {
    await done()
  }
})
