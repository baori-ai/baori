import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { walkPlan, type Plan } from '../packages/contract/src/index.js'
import { conditionCheckTable, refundPlanBytes, workerProofs } from './worker-acceptance-proofs.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const streams = 'runtime/internal/engine/testdata/refund-streams'
const goModule = 'github.com/baori-ai/baori/runtime/'
const allProving = Object.values(workerProofs).flat()

interface GoEvent {
  readonly Action?: string
  readonly Package?: string
  readonly Test?: string
}

function goResults(): ReadonlyMap<string, string> {
  const names = [...new Set(allProving.map((name) => name.slice(dirname(name).length + 1)))]
  const packages = [...new Set(allProving.map((name) => `./${dirname(name)}`))]
  const args = ['test', '-race', '-count=1', '-json', '-run', `^(${names.join('|')})$`, ...packages]
  const done = spawnSync('go', args, {
    cwd: join(root, 'runtime'),
    encoding: 'utf8',
    maxBuffer: 2 ** 28,
  })
  const results = new Map<string, string>()
  for (const line of done.stdout.split('\n').filter((one) => one.startsWith('{'))) {
    const event = JSON.parse(line) as GoEvent
    if (event.Test === undefined || event.Action === undefined) continue
    results.set(`${(event.Package ?? '').replace(goModule, '')}/${event.Test}`, event.Action)
  }
  return results
}

let ran: ReadonlyMap<string, string> | undefined

const assertProven = (id: string): void => {
  ran ??= goResults()
  const proving = workerProofs[id] ?? []
  assert.ok(proving.length > 0, `${id} names no Go test`)
  for (const name of proving) assert.equal(ran.get(name), 'pass', `${id}: ${name}`)
}

void test('AC-27: only an answer before the deadline counts, and a store caller naming no time is refused', () => {
  assertProven('AC-27')
})

void test('AC-28: every kind of late answer gets 409 and the sentence of FR-42', () => {
  assertProven('AC-28')
})

void test('AC-29: an unanswered approval stops with its reason, 0 sends and one alert; a reopen and fakes mode leave the deadline', () => {
  assertProven('AC-29')
})

void test('AC-30: approval.expired on a four-eyes approval names who answered and who did not', () => {
  assertProven('AC-30')
})

void test('AC-31: the sweep and a late answer raced under -race write one approval.expired before the finish', () => {
  assertProven('AC-31')
})

void test('AC-32: a new run after an expiry reaches the approval again and can send', () => {
  assertProven('AC-32')
})

void test('AC-33: the watch stops on cancel, and Wait never waits on a deadline', () => {
  assertProven('AC-33')
})

void test('AC-34: the refund runs at 40, 140 and 1200 keep their streams', () => {
  assertProven('AC-34')
})

void test('AC-35: the plan schema takes the six ops of a check and refuses the rest', () => {
  assertProven('AC-35')
})

const passesInItsWorkspace = (file: string, names?: string): void => {
  const [folder, rest] = file.startsWith('examples/')
    ? ['examples/acme-shop/agents', file.slice('examples/acme-shop/agents/'.length)]
    : ['packages/baori', file.slice('packages/baori/'.length)]
  const filter = names === undefined ? [] : ['--test-name-pattern', names]
  const args = ['--import', 'tsx', '--test', ...filter, rest]
  const env = { ...process.env }
  Reflect.deleteProperty(env, 'NODE_TEST_CONTEXT')
  const options = { cwd: join(root, folder), encoding: 'utf8' as const, env }
  const done = spawnSync(process.execPath, args, options)
  assert.equal(done.status, 0, `${file}:\n${done.stdout}${done.stderr}`)
  assert.doesNotMatch(done.stdout, /pass 0\b/, file)
}

void test('AC-36: each condition shape of FR-51 gets the check or the none stated', () => {
  passesInItsWorkspace(conditionCheckTable)
})

void test('AC-36: the refund plan compiles to plan.json key for key, with a check on largeRefund and fourEyes only', () => {
  passesInItsWorkspace(refundPlanBytes, 'compiles to the example plan, key for key')
  const file = join(root, 'packages/contract/examples/refund/plan.json')
  const plan = JSON.parse(readFileSync(file, 'utf8')) as Plan
  const checked: string[] = []
  walkPlan(plan, (step, path) => {
    if (step.condition?.check !== undefined) checked.push(path)
  })
  assert.deepEqual(checked, ['largeRefund', 'fourEyes'])
})

void test('AC-37: the guard own check gives the answer FR-53 states on each total', () => {
  assertProven('AC-37')
})

void test('AC-38: each kind of distrust asks people, with its own sentence', () => {
  assertProven('AC-38')
})

void test('AC-39: the line holds every number in the bound write, and the open routes are named', () => {
  assertProven('AC-39')
})

void test('AC-40: an approval raised by a disagreement has the ordinary exits', () => {
  assertProven('AC-40')
})

const git = (...args: string[]): { readonly ok: boolean; readonly out: string } => {
  const done = spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 })
  return { ok: done.status === 0, out: done.stdout }
}

const mergeBase = git('merge-base', 'HEAD', 'main')
const noBase = { skip: mergeBase.ok ? false : 'this checkout has no main to compare with' }
const rulingA = /"stepName":"(type|unlessType)","type":"STEP_FINISHED","untrusted":true/
const citedReply = /"stepName":"reply","type":"STEP_FINISHED","untrusted":true/
const replyReadsPolicies =
  /^(\{"input":\{[^}]*),"policies":\[[^\]]*\]\},"reads":\["order\.id","policies"\],(.*"stepName":"reply","type":"STEP_STARTED")/
const withoutStartInput = (line: string): string => {
  if (!line.includes('"type":"RUN_STARTED"')) return line
  const started = JSON.parse(line) as Record<string, unknown>
  delete started.input
  delete started.disclosure
  return JSON.stringify(started)
}
const withoutActor = (line: string): string =>
  withoutStartInput(line)
    .replace('{"actor":{"kind":"none"},', '{')
    .replace(rulingA, '"stepName":"$1","type":"STEP_FINISHED"')
    .replace(citedReply, '"stepName":"reply","type":"STEP_FINISHED"')
    .replace(replyReadsPolicies, '$1},"reads":["order.id"],$2')
const keptLine =
  /"(customerNotes|policies|rememberCustomerNotes|secondContact)"|"knowledge\.synced"/
const withoutKept = (lines: string[]): string[] =>
  lines
    .filter((line) => !keptLine.test(line))
    .map((line) =>
      line.replaceAll(/hmac-sha256:[0-9a-f]{64}/g, 'c-77').replaceAll(/(op|apr)_[0-9a-f]+/g, '$1'),
    )
/**
 * A captured stream as one compact line per event, keys in the order the file has them. The file on main and the one
 * here may be laid out differently by Prettier, so both are read as JSON and written again the same way.
 */
const eventLines = (text: string): string[] =>
  (JSON.parse(text) as unknown[]).map((event) => JSON.stringify(event))
const onMain = (file: string): string[] =>
  withoutKept(
    eventLines(git('show', `${mergeBase.out.trim()}:${streams}/${file}`).out).map(withoutActor),
  )
const now = (file: string): string[] =>
  withoutKept(eventLines(readFileSync(join(root, streams, file), 'utf8')).map(withoutActor))

void test(
  'AC-34: total-40.json is event-for-event identical to main but for the actor, INV-7, the ruling A mark and the cited reply',
  noBase,
  () => {
    assert.deepEqual(now('total-40.json'), onMain('total-40.json'))
  },
)

const withoutDeadline = (line: string): string =>
  line.replace(/"expiresAt":\d+,/, '').replace(/ \(answer by [^)]*\)/, '')

for (const file of ['total-140.json', 'total-1200.json']) {
  void test(`AC-34: ${file} differs from main only by what FR-48 names`, noBase, () => {
    const withoutSlack = (lines: string[]): string[] =>
      lines
        .filter((line) => !line.includes('"channel":"slack","outbox":true'))
        .map((line) => line.replace(',"slack":"#refund-approvals"', ''))
    assert.deepEqual(
      withoutSlack(now(file)).map(withoutDeadline),
      withoutSlack(onMain(file)).map(withoutDeadline),
    )
  })
}
