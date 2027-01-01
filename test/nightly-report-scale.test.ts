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

interface Check {
  readonly status: string
  readonly reason: string
}
type Expected = Readonly<Record<string, readonly [status: string, reason: RegExp]>>

/** What reads the same however fast the machine is: the checks that judge this agent, and those that never do. */
const ALWAYS: Expected = {
  '4': ['pass', /^lanes shuffled match the in-order result in /u],
  '5': ['skipped', /^the agent has no reduce loop$/u],
  '8': ['skipped', /run-folder-acceptance/u],
  '16': ['pass', /^no hidden dependency and no repeated action$/u],
  '20': ['skipped', /^a knowledge sync is not an agent's loop; /u],
}
const NEVER_KILLED =
  /^the run ended before any loop kept a checkpoint with items still to go, so the guard was never killed mid-batch; /u
/** A fast machine ends the five items before the loop keeps a checkpoint, so nothing is killed. */
const NOT_KILLED: Expected = { '6': ['skipped', NEVER_KILLED], '7': ['skipped', NEVER_KILLED] }
/** A slow machine reaches the checkpoint first. The report sends no outside action, so only the restart is judged. */
const KILLED: Expected = {
  '6': [
    'skipped',
    /^the run had sent no outside action when the guard was killed mid-batch, so none could be sent twice$/u,
  ],
  '7': [
    'pass',
    /^killed mid-batch, the run continued from its last checkpoint to the in-order result$/u,
  ],
}

/** Holds the lines of one scale run to the one of the two honest outcomes that its acceptance 7 names. */
function holdToOutcome(said: string): void {
  const checks = new Map<string, Check>(
    [...said.matchAll(/^nightly-report: acceptance (\d+) (\w+): (.*)$/gmu)].map(
      ([, id = '', status = '', reason = '']) => [id, { status, reason }],
    ),
  )
  const killed = checks.get('7')?.status !== 'skipped'
  const expected = { ...ALWAYS, ...(killed ? KILLED : NOT_KILLED) }
  assert.deepEqual([...checks.keys()].sort(), Object.keys(expected).sort(), said)
  for (const [id, { status, reason }] of checks) {
    const [wanted, words] = expected[id] ?? ['missing', /^$/u]
    assert.equal(status, wanted, `acceptance ${id}: ${reason}`)
    assert.match(reason, words, `acceptance ${id}`)
  }
}

void test('AC-31: baori test --scale passes acceptance 4 and 16 for the Nightly report on fakes, and of its own checks only the kill in the middle of a batch may be skipped', () => {
  const ran = spawnSync(process.execPath, [bin, 'test', '--scale'], {
    cwd: shopCopy(),
    encoding: 'utf8',
  })
  const said = `${ran.stdout}${ran.stderr}`
  assert.equal(ran.status, 0, said)
  holdToOutcome(said)
})

const SKIPPED_6 =
  'acceptance 6 skipped: the run had sent no outside action when the guard was killed mid-batch, so none could be sent twice'
const PASSED_7 =
  'acceptance 7 pass: killed mid-batch, the run continued from its last checkpoint to the in-order result'
const skippedUnkilled = (id: string): string =>
  `acceptance ${id} skipped: the run ended before any loop kept a checkpoint with items still to go, so the guard was never killed mid-batch; a loop checkpoints every 500 items or 5s under test-fast, so give it more items`

/** What two real runs printed on 1 January 2027, the second with fakes that answer after 5.5 and 9 seconds. */
const printed = (six: string, seven: string): string =>
  [
    'acceptance 4 pass: lanes shuffled match the in-order result in 2.18s',
    'acceptance 5 skipped: the agent has no reduce loop',
    six,
    seven,
    'acceptance 8 skipped: INDEX.md against the run database is proved by test/run-folder-acceptance.test.ts; the scale mode does not read run folders',
    'acceptance 16 pass: no hidden dependency and no repeated action',
    "acceptance 20 skipped: a knowledge sync is not an agent's loop; acceptance 20 is test/sync-run-acceptance.test.ts",
  ]
    .map((line) => `nightly-report: ${line}\n`)
    .join('')

void test('AC-31: a run that ended before the kill and a run that was killed are each held to their own words, and nothing else is let through', () => {
  holdToOutcome(printed(skippedUnkilled('6'), skippedUnkilled('7')))
  holdToOutcome(printed(SKIPPED_6, PASSED_7))
  const refused: Readonly<Record<string, readonly [six: string, seven: string]>> = {
    'killed, and 7 does not pass': [SKIPPED_6, skippedUnkilled('7')],
    'killed, and 7 failed': [SKIPPED_6, PASSED_7.replace(' pass:', ' fail:')],
    'killed, and 7 skipped for the reason of 6': [
      SKIPPED_6,
      SKIPPED_6.replace('acceptance 6', 'acceptance 7'),
    ],
    'killed, and 6 says it was not': [skippedUnkilled('6'), PASSED_7],
    'killed, and 6 repeated an action': [
      'acceptance 6 fail: repeated action after the forced restart at checked',
      PASSED_7,
    ],
    '6 skipped for another reason': ['acceptance 6 skipped: not tried', skippedUnkilled('7')],
    '7 skipped for another reason': [skippedUnkilled('6'), 'acceptance 7 skipped: not tried'],
    '6 is not printed': ['', skippedUnkilled('7')],
  }
  for (const [name, [six, seven]] of Object.entries(refused))
    assert.throws(
      () => {
        holdToOutcome(printed(six, seven))
      },
      assert.AssertionError,
      name,
    )
})
