import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'
import { startGuard, type Guard } from './worker-guard.js'

const controls = 'internal/controls/'
const control = 'internal/engine/control/'
const engine = 'internal/engine/'
const server = 'internal/server/'
const tickets = 'internal/tickets/'
const suite = 'internal/store/conformance/controls/'
const memory = 'internal/store/memory/'
const embedded = 'internal/store/embedded/'
const table = 'internal/store/sqlstore/controltable/'

const queued = `${engine}TestAC1ANewRunUnderPauseIsQueuedForLaterAndStartsOnceOnUnpause`
const refused = `${engine}TestAC6AC11ANewRunUnderStopIsRefusedAndUnderEmergencyStopBeforeItsChecks`
const doors = `${server}TestAC1AC6ANewRunIsQueuedUnderPauseAndRefusedWith503UnderStop`
const schedules = `${server}TestAC4AC9AC34AScheduleTimeIsSkippedUnderPauseAndStartsNothingUnderStop`
const answers = `${tickets}TestAC10AC15AC33ATicketIsRefusedUnderStopHeldUnderEmergencyStopAndAcceptedUnderPause`
const parked = `${engine}TestAC8AC13ARunParkedOnAnApprovalIsCancelledByStopAndHeldByEmergencyStop`
const held = `${engine}TestAC12AC30UnderEmergencyStopARunningRunIsHeldAndOnReleaseGoesOn`
const moves = `${controls}TestAC20AC21OnlyTheAllowedMovesApplyAndEveryOtherIsRefusedAndRecorded`
const cells = `${controls}TestINV1EveryCellOfTheB7TableHasItsOutcome`

void test(
  'AC-1: a new run under Pause is queued for later and starts once on Unpause',
  goProof(queued, doors),
)
void test(
  'AC-2 AC-3: under Pause running work finishes and parked runs keep waiting',
  goProof(
    cells,
    `${control}TestFR20FR22FR24StopAndEmergencyStopReachEveryWaitingParkedAndQueuedRun`,
  ),
)
void test(
  'AC-4: a schedule time under Pause is recorded as skipped with reason paused',
  goProof(schedules),
)
void test('AC-5: a ticket answer under Pause is accepted and kept', goProof(answers))
void test(
  'AC-6: a new run under Stop answers 503 with one sentence and stores nothing',
  goProof(doors, refused),
)
void test(
  'AC-7: a step running under Stop finishes once and the run ends stopped',
  goProof(
    `${engine}TestAC7UnderStopAStepRunningFinishesOnceAndTheRunEndsStoppedAtItsNextCheckpoint`,
  ),
)
void test(
  'AC-8: parked runs are cancelled by Stop with a reason and their approvals closed',
  goProof(
    parked,
    `${engine}TestAC8StopClosesAnApprovalWithNoDeadlineAndItsRemindersStop`,
    `${engine}TestAC8TheSweepTellsNoReminderOfAnEndedRun`,
  ),
)
void test(
  'AC-24: queued runs start once, in arrival order, from Unpause, the sweep or a restart',
  goProof(
    `${engine}TestAC24TwoProcessesActOnUnpauseAndEachQueuedRunStartsOnce`,
    `${engine}TestAC24AC1TheSweepStartsQueuedRunsAnUnpauseLeft`,
    `${engine}TestAC24ARestartStartsQueuedRunsAndPauseKeepsThem`,
    `${control}TestAC24OneProcessAtATimeStartsTheQueuedRuns`,
    'internal/engine/runlock/TestAC24AClaimIsHeldByOneProcessAtATime',
  ),
)
void test('AC-9 AC-14 AC-34: under Stop and Emergency stop schedules are off', goProof(schedules))
void test('AC-10 AC-33: a ticket under Stop is refused 410 with no token', goProof(answers))
void test(
  'AC-11: Emergency stop refuses a new run before its plan and input checks',
  goProof(refused),
)
void test(
  'AC-12: a step running under Emergency stop finishes once and the run is held',
  goProof(held),
)
void test('AC-13: held runs stay held when their deadlines pass', goProof(parked))
void test('AC-15: a ticket under Emergency stop is held, not delivered', goProof(answers))
void test(
  'AC-16: every cell of the B7 table behaves as ruled',
  goProof(cells, queued, refused, held, parked),
)
void test(
  'AC-16: a guard applies all three controls through the console API with no call out to Egret',
  { timeout: 300_000 },
  async () => {
    const egret = await outboundRecorder()
    const worker = await answeringWorker()
    const guard = await guardBehind(egret.url, worker.url)
    try {
      await everyControl(guard)
    } finally {
      await guard.stop()
      worker.stop()
      egret.stop()
    }
    assert.deepEqual(egret.heard(), [], 'the guard tried to reach out while applying the controls')
  },
)
void test(
  'AC-17 AC-18 AC-36: only the operator applies a control or reads the records, and every attempt is recorded',
  goProof(`${controls}TestAC18AC36AKeyWithoutOperatorIsRefusedRecordedAndSeesOnlyTheState`),
)
void test(
  'AC-19: a control posted from another site is refused 403, changes nothing and is recorded',
  goProof(`${server}TestAC19AControlPostedFromAnotherSiteIsRefusedAndRecorded`),
)
void test('AC-20 AC-21: only the allowed moves apply', goProof(moves))
void test(
  'AC-22: of two operators from one read only one applies',
  goProof(`${controls}TestAC22OfTwoOperatorsFromOneReadOnlyOneApplies`),
)
void test(
  'AC-23: runs queued for later follow the stronger control',
  goProof(`${engine}TestAC23RunsQueuedForLaterFollowTheParkedRunsOfTheStrongerControl`),
)
void test(
  'AC-25: a repeat key under Pause queues one run and a call refused under Stop starts fresh after Undo stop',
  goProof(
    `${server}TestAC25ARepeatKeyQueuesOneRunUnderPauseAndARefusedCallStartsFreshAfterUndoStop`,
  ),
)
void test(
  'AC-26 AC-27: every store obeys one control state and refuses a stale write',
  goProof(
    `${memory}TestAC26ControlsConformanceOnTheMemoryStore`,
    `${embedded}TestAC26ControlsConformanceOnTheEmbeddedStore`,
    `${suite}TestAC27ControlsConformanceRunsOnOneHandle`,
  ),
)
void test(
  'AC-28: a control the store did not take is not in force',
  goProof(
    `${controls}TestAC28AControlTheStoreDidNotTakeIsNotInForceAndAffectsNoRun`,
    `${table}TestAC28AControlOnABrokenDatabaseIsNotInForce`,
  ),
)
void test('AC-30: a released run goes on and a cancelled one ends stopped', goProof(held, parked))
void test(
  'AC-31: after Undo stop new runs start and runs cancelled by the Stop stay stopped',
  goProof(`${engine}TestAC31AfterUndoStopNewRunsStartAndStoppedRunsStayStopped`),
)
void test(
  'AC-35: a reason is plain text of at most 500 characters',
  goProof(`${controls}TestAC35AReasonIsPlainTextOfAtMost500CharactersAndMayBeLeftOut`),
)
void test(
  'AC-43: the step down of version 10 is refused while a control is in force',
  goProof(`${table}TestAC43TheStepDownIsRefusedUnderAControlOrWithHeldOrQueuedRuns`),
)
void test(
  'AC-45: a schedule time in the second a control is applied has exactly one outcome',
  goProof(`${server}TestAC45AScheduleTimeInTheSecondOfAControlHasExactlyOneOutcome`),
)

const asked = {
  plan: 1,
  agent: 'asked',
  version: '1.0.0',
  input: {},
  steps: [{ id: 'ask', kind: 'approval', approvers: ['lead'], via: { email: true } }],
}

/** Stands in for Egret and every other place outside: any request or tunnel it is asked for is heard. */
async function outboundRecorder(): Promise<{
  url: string
  heard: () => string[]
  stop: () => void
}> {
  const heard: string[] = []
  const recorder = createServer((request, response) => {
    heard.push(`${request.method ?? ''} ${request.url ?? ''}`)
    response.writeHead(502).end()
  })
  recorder.on('connect', (request: { url?: string }, socket: { destroy: () => void }) => {
    heard.push(`CONNECT ${request.url ?? ''}`)
    socket.destroy()
  })
  await new Promise<void>((resolve) => recorder.listen(0, '127.0.0.1', resolve))
  const { port } = recorder.address() as AddressInfo
  return {
    url: `http://127.0.0.1:${String(port)}`,
    heard: () => [...heard],
    stop: () => recorder.close(),
  }
}

/** A worker on this machine that maps every step's input to nothing, so an approval step waits. */
async function answeringWorker(): Promise<{ url: string; stop: () => void }> {
  const worker = createServer((request, response) => {
    request.resume()
    response
      .writeHead(200, { 'content-type': 'application/json' })
      .end(JSON.stringify({ input: {} }))
  })
  await new Promise<void>((resolve) => worker.listen(0, '127.0.0.1', resolve))
  const { port } = worker.address() as AddressInfo
  return { url: `http://127.0.0.1:${String(port)}`, stop: () => worker.close() }
}

/** A guard whose every call out of this machine goes through the recorder. */
async function guardBehind(proxy: string, worker: string): Promise<Guard> {
  const plans = mkdtempSync(join(tmpdir(), 'baori-controls-'))
  writeFileSync(join(plans, 'asked.json'), JSON.stringify(asked))
  const kept = { http: process.env.HTTP_PROXY, https: process.env.HTTPS_PROXY }
  process.env.HTTP_PROXY = proxy
  process.env.HTTPS_PROXY = proxy
  return startGuard(plans, worker).finally(() => {
    restore('HTTP_PROXY', kept.http)
    restore('HTTPS_PROXY', kept.https)
  })
}

function restore(name: string, value: string | undefined): void {
  if (value === undefined) Reflect.deleteProperty(process.env, name)
  else process.env[name] = value
}

async function statusOf(guard: Guard, runId: string): Promise<string> {
  const run = (await guard.get(`/api/runs/${runId}`)) as {
    status?: string
    run?: { status?: string }
  }
  return run.status ?? run.run?.status ?? ''
}

async function settled(guard: Guard, runId: string, want: string): Promise<void> {
  const deadline = performance.now() + 10_000
  while ((await statusOf(guard, runId)) !== want && performance.now() < deadline) {
    // Each read is a round trip to the guard, which paces the wait without a timer.
  }
  assert.equal(await statusOf(guard, runId), want, `run ${runId}`)
}

async function applied(guard: Guard, action: string): Promise<void> {
  const { status, json } = await guard.post(`/api/controls/${action}`, { reason: 'test 14' })
  assert.equal(status, 200, `${action}: ${JSON.stringify(json)}`)
}

async function parkedRun(guard: Guard): Promise<string> {
  const runId = await guard.start('asked', {})
  await settled(guard, runId, 'waiting')
  return runId
}

async function everyControl(guard: Guard): Promise<void> {
  const first = await parkedRun(guard)
  await applied(guard, 'pause')
  const queuedRun = await guard.start('asked', {})
  await settled(guard, queuedRun, 'queued')
  await settled(guard, first, 'waiting')
  await applied(guard, 'stop')
  await settled(guard, first, 'stopped')
  await settled(guard, queuedRun, 'stopped')
  assert.equal((await guard.post('/api/runs', { agent: 'asked', input: {} })).status, 503)
  await applied(guard, 'undoStop')
  const second = await parkedRun(guard)
  await applied(guard, 'emergencyStop')
  await settled(guard, second, 'held')
  assert.equal((await guard.post('/api/runs', { agent: 'asked', input: {} })).status, 503)
  await applied(guard, 'undoEmergencyStop')
  const { status } = await guard.post('/api/controls/held/release', {})
  assert.equal(status, 200)
  await settled(guard, second, 'waiting')
}
