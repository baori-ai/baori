import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Locator, Page } from 'playwright'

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

const history = ({ hash = '#runs', guard }: ShellOptions) =>
  openShell(browser, { hash, guard: { approvals: [], events: refundEvents(), ...guard } })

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

void test('AC-26: a run reads one UTC time and the same Started by in the table and its drawer', async () => {
  const { page, done } = await history({
    guard: { runs: [early, nobody], search: () => ({ runs: [found] }) },
  })
  try {
    const seen = async (run: string): Promise<readonly (string | null)[]> => {
      await rowOf(page, run).click()
      const drawer = page.getByRole('complementary', { name: `Run ${run}` })
      await drawer.getByText('Started (UTC)', { exact: true }).waitFor()
      await drawer.getByText('Started by', { exact: true }).waitFor()
      const facts = await factsOf(rowOf(page, run))
      assert.deepEqual(await factsOf(drawer), facts)
      return facts
    }
    const heads = page.getByRole('region', { name: 'All runs' })
    await heads.getByText('Started (UTC)', { exact: true }).waitFor()
    await heads.getByText('Started by', { exact: true }).waitFor()
    assert.deepEqual(await seen('run_ann'), ['2026-11-06 23:30', 'google#ann'])
    assert.deepEqual(await seen('run_nobody'), ['not recorded', 'not recorded'])
    assert.deepEqual(await axeViolations(page), [])
    await page
      .getByRole('group', { name: 'Status' })
      .getByRole('button', { name: /^Failed \d+$/ })
      .click()
    assert.deepEqual(await seen('run_found'), ['2026-11-05 09:05', 'schedule:refund'])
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
