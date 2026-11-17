import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  bin,
  devHeaders,
  eventsUntil,
  repo,
  startDev,
  triageCopy,
  stopLeftovers,
} from './cli-harness.js'
import { ticket } from './stories/triage-story.js'
import type { StreamEvent } from './worker-harness.js'

/** Five cents, in the currency config/models.ts prices support-triage's models in. */
const MOST_COST = 0.05

type Env = Readonly<Record<string, string | undefined>>

const set = (env: Env, ...names: readonly string[]): boolean =>
  env.BAORI_LIVE_SMOKE === '1' && names.every((name) => (env[name] ?? '') !== '')

/** 8.1 check 5 spends real tokens on a real Postgres store, so it needs the opt-in, a key and a server. */
const liveMemoryWanted = (env: Env): boolean =>
  set(env, 'ANTHROPIC_API_KEY', 'BAORI_STORE_POSTGRES_URL', 'BAORI_MEMORY_KEY')

/** 8.2 check 6 embeds with a real model on a Postgres server with the vector extension. */
const liveMeaningWanted = (env: Env): boolean =>
  set(env, 'ANTHROPIC_API_KEY', 'OPENAI_API_KEY', 'BAORI_STORE_POSTGRES_URL', 'BAORI_MEMORY_KEY')

/** 8.2 check 7 reads a real Drive folder through the person's own sign-in. */
const driveKeys = [
  'GOOGLE_DRIVE_CLIENT_ID',
  'GOOGLE_DRIVE_CLIENT_SECRET',
  'GOOGLE_DRIVE_REFRESH_TOKEN',
]
const liveDriveWanted = (env: Env): boolean =>
  set(env, 'ANTHROPIC_API_KEY', 'BAORI_STORE_POSTGRES_URL', 'BAORI_MEMORY_KEY', ...driveKeys)

const wanted = [
  {
    name: '8.1 check 5',
    on: liveMemoryWanted,
    needs: 'ANTHROPIC_API_KEY, BAORI_STORE_POSTGRES_URL, BAORI_MEMORY_KEY',
  },
  {
    name: '8.2 check 6',
    on: liveMeaningWanted,
    needs: 'and OPENAI_API_KEY on a server with pgvector',
  },
  { name: '8.2 check 7', on: liveDriveWanted, needs: `and ${driveKeys.join(', ')}` },
]

void test('AC-19: the live acceptance is off by default and names the variables to set', (t) => {
  for (const { on } of wanted) {
    assert.equal(on({}), false)
    assert.equal(on({ BAORI_LIVE_SMOKE: '1' }), false)
    assert.equal(on({ BAORI_LIVE_SMOKE: 'yes', ANTHROPIC_API_KEY: 'sk-ant-x' }), false)
  }
  const all = Object.fromEntries(
    [
      'ANTHROPIC_API_KEY',
      'OPENAI_API_KEY',
      'BAORI_STORE_POSTGRES_URL',
      'BAORI_MEMORY_KEY',
      ...driveKeys,
    ].map((name) => [name, 'x']),
  )
  for (const { on } of wanted) {
    assert.equal(on({ ...all, BAORI_LIVE_SMOKE: '1' }), true)
    assert.equal(on({ ...all, BAORI_LIVE_SMOKE: '1', ANTHROPIC_API_KEY: '' }), false)
  }
  for (const { name, on, needs } of wanted)
    if (!on(process.env))
      t.diagnostic(`${name} did not run and spent nothing: set BAORI_LIVE_SMOKE=1 and ${needs}`)
})

void test('TD-01M7ASCP1PVF9A6MBQ06X9100P: the live checks AC-16 to AC-18 stay off until they are asked for', () => {
  assert.deepEqual(
    wanted.map(({ name, on }) => [name, on({})]),
    [
      ['8.1 check 5', false],
      ['8.2 check 6', false],
      ['8.2 check 7', false],
    ],
  )
})

/** A copy of support-triage on the Postgres store; the example's own files and captured hashes stay as they are. */
function liveShop(drive: boolean): string {
  const root = triageCopy()
  const connections = join(root, 'config', 'connections.ts')
  let text = readFileSync(connections, 'utf8').replace(
    "  shop: { driver: 'fakes' },",
    "  shop: { driver: 'fakes' },\n  store: { driver: 'postgres', url: env('BAORI_STORE_POSTGRES_URL') },",
  )
  if (drive)
    text = text.replace(
      "  drive: { driver: 'fakes' },",
      "  drive: {\n    driver: 'google-drive',\n    clientId: env('GOOGLE_DRIVE_CLIENT_ID'),\n" +
        "    clientSecret: env('GOOGLE_DRIVE_CLIENT_SECRET'),\n  },",
    )
  writeFileSync(connections, text)
  writeFileSync(
    join(root, 'config', 'store.ts'),
    "import { defineStore } from 'baori'\n\nexport const store = defineStore({ connection: 'store' })\n",
  )
  return root
}

/** Builds the copy and stores the test refresh token sealed through guard store, as baori connect would. */
function keepDriveToken(root: string): void {
  execFileSync(process.execPath, [bin, 'build'], { cwd: root, stdio: 'ignore' })
  const built = join(root, '.baori')
  execFileSync(
    'go',
    [
      ...['run', './cmd/guard', 'store', 'sign-in', 'keep', '--connection', 'drive'],
      ...[
        '--token-env',
        'GOOGLE_DRIVE_REFRESH_TOKEN',
        '--store',
        join(root, 'storage', 'baori.db'),
      ],
      ...[
        '--store-config',
        join(built, 'store.json'),
        '--connections',
        join(built, 'connections.json'),
      ],
    ],
    { cwd: join(repo, 'runtime'), stdio: 'ignore' },
  )
}

interface Live {
  readonly view: string
  readonly stop: () => Promise<void>
}

async function liveDev(root: string): Promise<Live> {
  const dev = startDev({ cwd: root, args: ['--live'], detached: true })
  await dev.serving()
  return {
    view: dev.value(/View: (\S+)\//),
    stop: async () => {
      if (dev.child.exitCode === null) process.kill(-(dev.child.pid ?? 0), 'SIGINT')
      await dev.ended
      stopLeftovers()
    },
  }
}

async function triage(view: string, input: object): Promise<StreamEvent[]> {
  const started = await fetch(`${view}/api/runs`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...devHeaders },
    body: JSON.stringify({ agent: 'triage', input }),
  })
  const { runId } = (await started.json()) as { runId: string }
  return eventsUntil(`${view}/api/runs/${runId}/events`, (events) =>
    events.some((event) => event.type === 'RUN_FINISHED' || event.type === 'RUN_ERROR'),
  )
}

const spent = (events: readonly StreamEvent[]): number => {
  const total = events.filter((event) => event.name === 'cost.updated').at(-1)?.value?.runTotal as
    { money?: { amount: number } } | undefined
  return total?.money?.amount ?? 0
}

const searchedOf = (events: readonly StreamEvent[]): Record<string, unknown> =>
  events.find((event) => event.name === 'knowledge.searched')?.value ?? {}

const sara = (body: string): Record<string, string> =>
  ticket({ id: 'T-41', customerId: 'C-21', orderId: 'A-1002', body })

if (liveMemoryWanted(process.env)) {
  void test('AC-16, 8.1 check 5: after a restart on Postgres the second ticket still recalls Sara', async (t) => {
    const root = liveShop(false)
    const first = await liveDev(root)
    const before = await triage(first.view, sara('My order has not arrived.')).finally(first.stop)
    const second = await liveDev(root)
    const after = await triage(
      second.view,
      sara('Still nothing. My parcel has not arrived.'),
    ).finally(second.stop)
    t.diagnostic(`AC-16 cost ${String(spent(before) + spent(after))}`)
    const recalled = after.find((event) => event.name === 'memory.recalled')?.value ?? {}
    assert.notEqual(recalled.defaults, true)
    assert.ok(after.some((event) => event.name === 'notify.sent'))
    assert.ok(spent(before) + spent(after) < MOST_COST)
  })
}

if (liveMeaningWanted(process.env)) {
  void test('AC-17, 8.2 check 6: money back finds the returns passage by meaning, its cost in the budget', async (t) => {
    const live = await liveDev(liveShop(false))
    const events = await triage(
      live.view,
      ticket({
        id: 'T-42',
        customerId: 'C-30',
        orderId: 'A-1003',
        body: 'I want my money back for worn shoes',
      }),
    ).finally(live.stop)
    t.diagnostic(`AC-17 cost ${String(spent(events))}`)
    const searched = searchedOf(events)
    assert.equal(searched.search, 'meaning')
    assert.ok(searched.cost !== undefined)
    assert.ok(JSON.stringify(searched.passages).includes('Returns'))
    assert.ok(spent(events) > 0 && spent(events) < MOST_COST)
  })
}

if (liveDriveWanted(process.env)) {
  void test('AC-18, 8.2 check 7: a Drive source and the folder answer one search together', async (t) => {
    const root = liveShop(true)
    keepDriveToken(root)
    const live = await liveDev(root)
    const events = await triage(
      live.view,
      ticket({
        id: 'T-43',
        customerId: 'C-31',
        orderId: 'A-1003',
        body: 'Can I return shoes I wore once?',
      }),
    ).finally(live.stop)
    t.diagnostic(`AC-18 cost ${String(spent(events))}`)
    const sources = new Set(
      ((searchedOf(events).passages ?? []) as { source?: string }[]).map(
        (passage) => passage.source,
      ),
    )
    assert.ok(sources.has('knowledge/policies') && sources.size > 1, [...sources].join(', '))
    assert.ok(spent(events) < MOST_COST)
  })
}
