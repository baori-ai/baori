import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { bin, shop, shopCopy } from './cli-harness.js'
import { finished, startRig, type StreamEvent } from './worker-harness.js'

const ORDERS = ['A-1001', 'A-1002', 'A-1003', 'A-1004', 'A-1005']
const ITEM = /^checked\/(.+)\.returned$/u

interface Played {
  readonly outcome: unknown
  readonly result: unknown
  /** What each finished item step answered, by order, in the order they finished. */
  readonly items: readonly (readonly [string, unknown])[]
}

const itemsOf = (seen: readonly StreamEvent[]): Played['items'] =>
  seen
    .filter(({ type, status }) => type === 'STEP_FINISHED' && status === 'done')
    .flatMap(({ stepName, output }) => {
      const order = ITEM.exec(String(stepName))?.[1]
      return order === undefined ? [] : [[order, output] as const]
    })

/** Plays the Nightly report of a project once on fakes, on a real guard and worker. */
async function playReport(root: string): Promise<Played> {
  const rig = await startRig({ root, agent: 'nightly-report' })
  try {
    const seen = await rig.guard.events(await rig.guard.start('nightly-report', {}), finished)
    const last = seen.at(-1)
    return { outcome: last?.outcome, result: last?.result, items: itemsOf(seen) }
  } finally {
    await rig.stop()
  }
}

void test('AC-28: the Nightly report on fakes finishes one step for each of the five orders, none twice, and still counts 0', async () => {
  const played = await playReport(shop)
  assert.equal(played.outcome, 'completed')
  assert.deepEqual(played.items.map(([order]) => order).sort(), ORDERS)
  assert.deepEqual(played.result, { returned: 0 })
})

void test('AC-29: with one of the five orders returned, only its step answers true and the report counts 1', async () => {
  const root = shopCopy()
  const fakes = join(root, 'app/fakes/shop.ts')
  const before = readFileSync(fakes, 'utf8')
  const after = before.replace(/(id: 'A-1003'.*status: )'delivered'/u, "$1'returned'")
  assert.notEqual(after, before)
  writeFileSync(fakes, after)
  const played = await playReport(root)
  assert.equal(played.outcome, 'completed')
  assert.deepEqual(
    [...played.items].sort(([a], [b]) => a.localeCompare(b)),
    ORDERS.map((order) => [order, order === 'A-1003']),
  )
  assert.deepEqual(played.result, { returned: 1 })
})

/** The checks that judge this agent, each with the words of its pass. */
const MUST_PASS = {
  '4': /lanes shuffled match the in-order result/u,
  '16': /no hidden dependency and no repeated action/u,
}
/** The kill in the middle of a batch: five items may end before a checkpoint is kept with items still to go. */
const MAY_SKIP = { '6': /never killed mid-batch/u, '7': /never killed mid-batch/u }
/** What does not apply to this agent or is proved elsewhere, so it is skipped for every loop like this one. */
const NOT_ITS_OWN = {
  '5': /the agent has no reduce loop/u,
  '8': /run-folder-acceptance/u,
  '20': /a knowledge sync is not an agent's loop/u,
}

void test('AC-31: baori test --scale passes acceptance 4 and 16 for the Nightly report on fakes, and of its own checks only the kill in the middle of a batch may be skipped', () => {
  const ran = spawnSync(process.execPath, [bin, 'test', '--scale'], {
    cwd: shopCopy(),
    encoding: 'utf8',
  })
  const said = `${ran.stdout}${ran.stderr}`
  assert.equal(ran.status, 0, said)
  const checks = new Map(
    [...said.matchAll(/^nightly-report: acceptance (\d+) (\w+): (.*)$/gmu)].map(
      ([, id = '', status = '', reason = '']) => [id, { status, reason }],
    ),
  )
  const known = { ...MUST_PASS, ...MAY_SKIP, ...NOT_ITS_OWN }
  assert.deepEqual([...checks.keys()].sort(), Object.keys(known).sort(), said)
  for (const [id, words] of Object.entries(known)) {
    const { status, reason } = checks.get(id) ?? { status: 'missing', reason: '' }
    if (id in MUST_PASS) assert.equal(status, 'pass', `acceptance ${id}: ${reason}`)
    if (id in NOT_ITS_OWN) assert.equal(status, 'skipped', `acceptance ${id}: ${reason}`)
    if (status === 'skipped' || id in MUST_PASS) assert.match(reason, words)
    else assert.equal(status, 'pass', `acceptance ${id}: ${reason}`)
  }
})
