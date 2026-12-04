import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import type { Event } from '@baori/contract'

import { reduceView } from '../src/state/reduce-view.js'
import { liveCardRun } from '../src/state/replay.js'
import { landedAt, nextChangeAt } from '../src/state/story/story-clock.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { packageRoot, requireFreshBundle } from './bundle-support.js'
import { eventsOf, refundEvents, refundPlan } from './events-support.js'
import { heldRow, opened, startedRuns } from './page-support.js'
import { openBrowser } from './walk-support.js'

const landedInStoryOrder = (events: readonly Event[]): readonly Event[] => {
  const story = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })
  const landed: Event[] = []
  let t: number | undefined = 0
  while (t !== undefined) {
    landed.push(...story.events.slice(landed.length, landedAt(story.beats, t)))
    t = nextChangeAt(story.beats, t)
  }
  return landed
}

const foldView = (events: readonly Event[]): ViewState =>
  events.reduce((state, event) => reduceView(state, { type: 'event', event }), emptyView)

void test('AC-15: a story replay lands every event once in seq order and folds to the live state', () => {
  for (const events of [refundEvents(), eventsOf('events-expired.jsonl')]) {
    const landed = landedInStoryOrder(events)
    assert.deepEqual(
      landed.map(({ seq }) => seq),
      events.map(({ seq }) => seq),
    )
    assert.deepEqual(foldView(landed), foldView(events))
  }
})

const failedRun = (): readonly Event[] => [
  ...refundEvents().slice(0, 45),
  {
    type: 'STEP_FINISHED',
    timestamp: 2,
    runId: 'r',
    seq: 46,
    stepName: 'refund',
    step: { id: 'refund', path: 'refund', kind: 'tool' },
    status: 'failed',
    error: 'payments service unavailable',
  },
  {
    type: 'RUN_FINISHED',
    timestamp: 3,
    runId: 'r',
    seq: 47,
    outcome: 'failed',
    stoppedBy: { id: 'refund', path: 'refund', kind: 'tool' },
  },
]

void test('AC-25: a stopped or failed run plays every event in order and no caption calls it refunded', () => {
  for (const events of [eventsOf('events-expired.jsonl'), failedRun()]) {
    const landed = landedInStoryOrder(events)
    assert.deepEqual(landed, events)
    const story = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })
    for (const { caption } of story.beats) assert.doesNotMatch(caption, /refunded|completed/i)
    assert.match(story.beats.at(-2)?.caption ?? '', /^Stopped at the /)
    assert.equal(story.beats.at(-1)?.kind, 'credits')
  }
})

const sourcesUnder = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile() && /\.tsx?$/.test(entry.name))
    .map((entry) => join(entry.parentPath, entry.name))

void test('AC-26: src/state imports nothing from the diagram, components or hooks, and the flat replay is gone', () => {
  const state = sourcesUnder(join(packageRoot, 'src/state'))
  for (const file of state) {
    assert.doesNotMatch(
      readFileSync(file, 'utf8'),
      /from '(\.\.\/)+(diagram|components|hooks)\//,
      file,
    )
  }
  const story = sourcesUnder(join(packageRoot, 'src/state/story'))
  for (const folder of new Set(story.map(dirname))) {
    const count = story.filter((file) => dirname(file) === folder).length
    assert.ok(count <= 12, `${String(count)} files in ${folder}`)
  }
  for (const file of sourcesUnder(join(packageRoot, 'src'))) {
    assert.doesNotMatch(readFileSync(file, 'utf8'), /replaySchedule|READING_PACE_MS/, file)
  }
  const own = readFileSync(join(packageRoot, 'test/replay.test.ts'), 'utf8')
  assert.equal(own.match(/import \{ liveCardRun \}/g)?.length, 1)
})

void test('FR-48: a run holding an approval or a write, or still going, opens live and not as a replay', () => {
  assert.equal(liveCardRun('completed', 1), true)
  assert.equal(liveCardRun('waiting', 0), true)
  assert.equal(liveCardRun('parked', 0), true)
  assert.equal(liveCardRun('running', 0), true)
  assert.equal(liveCardRun('completed', 0), false)
  assert.equal(liveCardRun('failed', 0), false)
})

let browser: Browser | undefined

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser?.close()
})

const stored = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const openStored = async (): ReturnType<typeof opened> => {
  assert.ok(browser !== undefined)
  const open = await opened(browser, { runs: [stored], events: refundEvents() })
  await open.page.locator('[data-run="run_done"]').click()
  await open.page.getByRole('region', { name: 'Story player' }).waitFor()
  return open
}

// @obligation AC-1301
void test('AC-1301: a stored run in Technical view shows its player, and Space starts no run', async () => {
  const { page, guard, done } = await openStored()
  try {
    await page.getByRole('button', { name: 'Technical', exact: true }).click()
    assert.equal(await page.getByRole('region', { name: 'Story player' }).count(), 1)
    await page.evaluate(() => {
      ;(document.activeElement as HTMLElement | null)?.blur()
    })
    await page.keyboard.press('Space')
    assert.equal(startedRuns(guard), 0)
  } finally {
    await done()
  }
})

// @obligation AC-1302
void test('AC-1302: in a replay the header Play reads Play a new sample and the notice says so', async () => {
  const { page, done } = await openStored()
  try {
    assert.equal(
      await page.getByRole('button', { name: 'Play a new sample', exact: true }).count(),
      1,
    )
    assert.equal(await page.getByRole('button', { name: 'Play', exact: true }).count(), 0)
    const text = (await page.locator('main').textContent()) ?? ''
    assert.doesNotMatch(text, /no run starts/)
    assert.match(text, /Replay of a stored run/)
  } finally {
    await done()
  }
})
