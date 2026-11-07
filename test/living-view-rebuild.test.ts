import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { cpSync, mkdtempSync, readFileSync, rmSync, utimesSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import {
  bin,
  eventsUntil,
  isGone,
  pidsUnder,
  repo,
  shop,
  startDev,
  stopLeftovers,
  type Dev,
} from './cli-harness.js'
import { finished, type StreamEvent } from './worker-harness.js'

const json = { 'content-type': 'application/json' }
const nearby = join(repo, 'test/__fixtures__')
const copies: string[] = []

after(() => {
  stopLeftovers()
  for (const copy of copies) rmSync(copy, { recursive: true, force: true })
})

const copyOfShop = (): string => {
  const root = mkdtempSync(join(nearby, 'tmp-'))
  copies.push(root)
  cpSync(shop, root, {
    recursive: true,
    filter: (source) => !/\/(node_modules|\.baori)(\/|$)/.test(source.slice(shop.length)),
  })
  return root
}

const edit = (root: string, file: string, change: (text: string) => string): void => {
  const path = join(root, file)
  writeFileSync(path, change(readFileSync(path, 'utf8')))
}

interface Up {
  readonly dev: Dev
  readonly root: string
  readonly view: string
}

const SECOND_ORDER = "{ id: 'A-1003', total: 150, currency: 'EUR', status: 'delivered' },"

const up = async (): Promise<Up> => {
  const root = copyOfShop()
  edit(root, 'app/fakes/shop.ts', (text) =>
    text.replace('const orders: readonly Order[] = [', (found) => `${found}\n  ${SECOND_ORDER}`),
  )
  const dev = startDev({ cwd: root, detached: true })
  await dev.serving()
  return { dev, root, view: dev.value(/View: (\S+)\//) }
}

const down = async ({ dev }: Up): Promise<void> => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
}

const read = async <T>({ view }: Up, path: string): Promise<T> =>
  (await (await fetch(`${view}${path}`)).json()) as T

const digestOf = async (up: Up): Promise<string> => {
  const { agents } = await read<{ agents: { agent: string; digest: string }[] }>(up, '/api/agents')
  return agents.find(({ agent }) => agent === 'refund')?.digest ?? ''
}

const workers = async (up: Up) =>
  (
    await read<{ workers: { address: string; current: boolean; liveRuns: number }[] }>(
      up,
      '/api/workers',
    )
  ).workers

const startRun = async (up: Up, orderId?: string): Promise<string> => {
  const { samples } = await read<{ samples: Record<string, unknown>[] }>(up, '/api/agents/refund')
  const input = { ...samples[0], ...(orderId === undefined ? {} : { orderId }) }
  const answer = await fetch(`${up.view}/api/runs`, {
    method: 'POST',
    headers: json,
    body: JSON.stringify({ agent: 'refund', input }),
  })
  return ((await answer.json()) as { runId: string }).runId
}

const eventsOf = (up: Up, runId: string, until: (seen: readonly StreamEvent[]) => boolean) =>
  eventsUntil(`${up.view}/api/runs/${runId}/events`, until)

const asked = (events: readonly StreamEvent[]): boolean =>
  events.some((event) => event.name === 'approval.requested')

const holdRun = async (up: Up, orderId?: string): Promise<string> => {
  const runId = await startRun(up, orderId)
  await eventsOf(up, runId, asked)
  return runId
}

const approve = async (up: Up, runId: string): Promise<void> => {
  const { approvals } = await read<{
    approvals: { id: string; runId: string; revision: number }[]
  }>(up, '/api/approvals')
  const row = approvals.find((pending) => pending.runId === runId)
  assert.ok(row !== undefined)
  const answered = await fetch(`${up.view}/api/approvals/${row.id}`, {
    method: 'POST',
    headers: json,
    body: JSON.stringify({ decision: 'approved', by: 'local developer', revision: row.revision }),
  })
  assert.equal(answered.status, 200)
}

const referenceOf = async (up: Up, runId: string): Promise<string> => {
  const seen = await eventsOf(up, runId, finished)
  const refund = seen.find((event) => event.type === 'STEP_FINISHED' && event.stepName === 'refund')
  return (refund?.output as { reference: string }).reference
}

const newCode = (root: string): void => {
  edit(root, 'app/fakes/payments.ts', (text) => text.replace('`R-${orderId}', '`NEW-${orderId}'))
}

const build = (root: string): void => {
  execFileSync(process.execPath, [bin, 'build'], { cwd: root, stdio: 'ignore' })
}

const until = async (done: () => Promise<boolean>): Promise<void> => {
  const stop = performance.now() + 60_000
  while (!(await done())) {
    assert.ok(performance.now() < stop, 'it never happened')
  }
}

const sealedOf = (dev: Dev): number[] =>
  pidsUnder(dev.child.pid ?? 0).filter((pid) =>
    spawnSync('ps', ['-o', 'command=', '-p', String(pid)], { encoding: 'utf8' }).stdout.includes(
      'child-entry',
    ),
  )

void test('AC-18: a rebuild keeps the guard and a held run on the old code, and the old worker then stops', async () => {
  const running = await up()
  try {
    const guardPids = pidsUnder(running.dev.child.pid ?? 0)
    const before = await digestOf(running)
    const held = await holdRun(running)
    const oldSealed = sealedOf(running.dev)
    edit(running.root, 'app/support/tools/LookupOrder.ts', (text) =>
      text.replace('Look up the order', 'Find the order'),
    )
    newCode(running.root)
    build(running.root)
    await until(async () => (await digestOf(running)) !== before)
    assert.ok(guardPids.every((pid) => !isGone(pid)))
    const fresh = await holdRun(running, 'A-1003')
    await approve(running, fresh)
    assert.match(await referenceOf(running, fresh), /^NEW-/)
    const { approvals } = await read<{ approvals: { runId: string }[] }>(running, '/api/approvals')
    assert.ok(approvals.some(({ runId }) => runId === held))
    assert.equal((await workers(running))[0]?.liveRuns, 1)
    await approve(running, held)
    assert.match(await referenceOf(running, held), /^R-/)
    await until(async () => (await workers(running))[0]?.liveRuns === 0)
    await until(() => Promise.resolve(oldSealed.every(isGone)))
    assert.ok(running.dev.lines().some((line) => line.startsWith('Rebuilt:')))
  } finally {
    await down(running)
  }
})

void test('AC-19: a rebuild that changes only a tool body keeps the digest, and a new run uses the new code', async () => {
  const running = await up()
  try {
    const before = await digestOf(running)
    newCode(running.root)
    build(running.root)
    await running.dev.waitFor('Rebuilt:')
    assert.equal(await digestOf(running), before)
    assert.equal((await workers(running)).length, 2)
    const fresh = await holdRun(running)
    await approve(running, fresh)
    assert.match(await referenceOf(running, fresh), /^NEW-/)
  } finally {
    await down(running)
  }
})

void test('AC-20: a rebuild landing a project that will not load keeps the old pair and says so in one sentence', async () => {
  const running = await up()
  try {
    const before = await digestOf(running)
    edit(
      running.root,
      'app/support/tools/IssueRefund.ts',
      () => "throw new Error('this project will not load')\n",
    )
    const plan = join(running.root, '.baori/plans/refund.json')
    const later = new Date(Date.now() + 5000)
    utimesSync(plan, later, later)
    await running.dev.waitFor('The rebuild did not land')
    assert.equal(await digestOf(running), before)
    assert.equal((await workers(running)).length, 1)
    const fresh = await holdRun(running)
    await approve(running, fresh)
    assert.match(await referenceOf(running, fresh), /^R-/)
    const sentence = running.dev.lines().filter((line) => line.includes('The rebuild did not land'))
    assert.equal(sentence.length, 1)
  } finally {
    await down(running)
  }
})

void test('FR-20: a duplicate plan file is tried a bounded number of times, then named once', async () => {
  const running = await up()
  try {
    const plans = join(running.root, '.baori/plans')
    writeFileSync(join(plans, 'copy.json'), readFileSync(join(plans, 'refund.json')))
    await running.dev.waitFor('both declare the agent refund')
    assert.equal((await workers(running)).length, 1)
    const said = running.dev.lines().filter((line) => line.includes('The rebuild did not land'))
    assert.equal(said.length, 1)
    assert.match(said[0] ?? '', /keep one of them/)
  } finally {
    await down(running)
  }
})
