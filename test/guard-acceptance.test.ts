import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const runtime = join(root, 'runtime')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'
const coverageFloor = 95
const maxOutput = 256 * 1024 * 1024

/**
 * Which Go tests prove which acceptance criterion of the Go runtime change, as package/TestName.
 *
 * This file exists because paqad's ac-test-mapping gate reads titles in .test.ts files and never
 * scans _test.go, so the Go tests' @obligation tags do not count (decision
 * D-01M6JKVDQH2F6EH6KVRHC3VCWN). It can go once paqad reads _test.go. The table is written out by
 * hand and a test below holds it equal to the tags. AC-20 has no Go test: it runs the gates.
 * AC-23's Go test cannot fail until the guard reads a secret; that weakness is recorded as debt.
 */
const provenBy: Record<string, string[]> = {
  'AC-1': [
    'internal/plan/TestDecodeRefusesWhatTheContractDoesNotAllow',
    'internal/plan/TestDecodingAndEncodingTheExampleGivesTheSameJSON',
    'internal/plan/TestExamplePlanDecodesWithTheFieldsTheGuardUses',
  ],
  'AC-2': [
    'internal/engine/TestStepsRunInPlanOrder',
    'internal/engine/TestTheRefundPlanRunsInTheOrderOfTheExampleStream',
  ],
  'AC-3': [
    'internal/engine/TestARequiredChildsFailureCancelsItsSiblingAndFailsTheGroup',
    'internal/engine/TestAnOptionalChildsFailureLeavesItsKeyNullAndTheRunContinues',
  ],
  'AC-4': ['internal/engine/TestAGateThatFailsStopsTheRun'],
  'AC-5': [
    'internal/engine/TestTheRefundIsApprovedWithAChangeAndFinishesWithIt',
    'internal/engine/TestTheRunWaitsAtAnApprovalAndAnAnswerWithAChangeFinishesIt',
  ],
  'AC-6': ['internal/engine/TestTheExecuteTimeCheckRefusesAWriteThatChanged'],
  'AC-7': [
    'internal/engine/TestASecondAnswerIsRefusedAndDoesNotResumeTheRunAgain',
    'internal/engine/TestTwoAnswersAtOnceResumeTheRunOnce',
  ],
  'AC-8': [
    'internal/engine/TestAWriteWithNoAnswerIsUnknownAndASameIdRetryResolvesIt',
    'internal/engine/TestTheFallbackRunsAfterAFailedOutcome',
  ],
  'AC-9': [
    'internal/engine/TestAChangedInputUnderTheSameOperationIsRefused',
    'internal/engine/TestAWriteGoesFromPendingThroughSentToDone',
    'internal/engine/TestAWriteIsOnRecordBeforeItLeaves',
    'internal/engine/TestEveryTryOfAWriteReusesItsOperationIdAndAnotherRunGetsANewOne',
  ],
  'AC-10': [
    'internal/engine/TestASecondClaimOfTheSameKeyIsRefusedEveryTime',
    'internal/store/memory/TestAKeyIsClaimedByOneOperationEver',
  ],
  'AC-11': ['internal/engine/TestATenMinuteWaitInFakesModeIsShortened'],
  'AC-12': [
    'internal/engine/TestADeliveredEventResumesTheRunOnceWithItsPayload',
    'internal/engine/TestAnEventThatDoesNotMatchLeavesTheRunWaiting',
  ],
  'AC-13': ['internal/engine/TestCostsAddUpExactly'],
  'AC-14': [
    'internal/engine/TestTheRefundIsApprovedWithAChangeAndFinishesWithIt',
    'internal/schema/TestCompileRefusesWhatItCannotCheck',
    'internal/schema/TestEveryLineOfTheExampleStreamIsValid',
  ],
  'AC-15': [
    'internal/server/TestABadFromIsRefused',
    'internal/server/TestASubscriberAttachedMidRunGetsEveryLaterEventExactlyOnce',
    'internal/server/TestReplayStartsAtTheAskedSeqAndRunsToTheEnd',
    'internal/server/TestTheEventsOfAnUnknownRunAreNotFound',
  ],
  'AC-16': ['internal/engine/TestAResumedRunMakesNoSecondCallForFinishedSteps'],
  'AC-17': [
    'internal/engine/TestAPersonSayingItDidNotHappenFailsTheStepWithoutItsFallback',
    'internal/engine/TestAPersonSayingTheWriteHappenedCarriesTheRunOn',
    'internal/engine/TestASecondSettlementIsRefused',
    'internal/server/TestAParkedRunIsListedAndSettledOnceOverTheAPI',
  ],
  'AC-18': ['internal/engine/TestAPlanTheGuardCannotRunIsRefusedBeforeAnyStep'],
  'AC-19': [
    'cmd/guard/TestOutsideEventsFromAnotherMachineAreRefused',
    'cmd/guard/TestServeAnswersTheAPIAndStopsWhenCancelled',
  ],
  'AC-21': [
    'internal/server/TestAClientFollowsARunLiveThroughTheApprovalToTheEnd',
    'internal/server/TestAClientSeesADeclineStopTheRun',
    'internal/server/TestARunStartsAtOnceAndAnAnswerOverTheAPIFinishesIt',
  ],
  'AC-22': [
    'internal/engine/TestAReadRetriesAnyBadAnswerFromTheWorker',
    'internal/engine/TestAReadThatKeepsFailingUsesItsFallbackOrFails',
    'internal/engine/TestAWorkerUnreachableForTheWholeRunEndsItWithARunError',
  ],
  'AC-23': ['internal/engine/TestTheWorkerAndTheEventsNeverSeeASecretValue'],
  'AC-24': [
    'cmd/guard/TestBadCommandsAndFlagsAnswerASentence',
    'internal/server/TestOversizedUnknownAndMalformedBodiesAreRefusedEverywhere',
  ],
  'AC-25': [
    'internal/engine/TestAnAnswerRaisingTheAmountIsRefusedAndLeavesTheSlotOpen',
    'internal/server/TestARaiseOverTheAPIIsRefusedWithASentence',
    'internal/store/memory/TestARefusedRaiseRecordsNothingAndLeavesTheSlotOpen',
  ],
  'AC-26': ['internal/engine/TestAFailedApprovalRefusesItsWriteEvenWhenThePlanCarriesOn'],
  'AC-27': ['internal/server/TestAPostThatLooksWrongIsRefusedEverywhereAndChangesNothing'],
  'AC-28': [
    'internal/engine/TestALaterChangeNeedsTheEarlierApproverAgainBeforeTheWriteRuns',
    'internal/store/memory/TestAChangeInvalidatesEarlierApprovalsOnlyWhenItChangesSomething',
  ],
  'AC-29': [
    'internal/engine/TestTheSameSettlementTwiceNeverLandsOnTheOtherWrite',
    'internal/server/TestTheSameSettlementPostedTwiceGetsAConflictAndTheOtherWriteStaysUnknown',
  ],
  'AC-30': ['internal/engine/TestLoweringTheAmountDoesNotDropTheSecondApprovalOfALargeOrder'],
  'AC-31': [
    'internal/engine/TestABindingNeverCrossesASubAgentInEitherDirection',
    'internal/engine/TestANestedStepWithTheSameIdNeverTakesTheBindingFromTheRealWrite',
  ],
  'AC-32': ['internal/engine/TestAnEarlierChangeSurvivesALaterChangeToAnotherField'],
  'AC-33': ['internal/server/TestAnAnswerFromBeforeAChangeGetsAConflictAndRecordsNothing'],
  'AC-34': [
    'internal/engine/TestANumberHeldAsTextCannotBeRaisedAndTheWriteIsNotSent',
    'internal/engine/TestAnAmountBelowZeroIsRefusedAndTheWriteIsNotSent',
  ],
}

interface Run {
  failed: boolean
  stdout: string
  stderr: string
}

const run = (command: string, args: string[]): Promise<Run> =>
  new Promise((resolve) => {
    execFile(command, args, { cwd: runtime, maxBuffer: maxOutput }, (error, stdout, stderr) => {
      resolve({ failed: error !== null, stdout, stderr })
    })
  })

const packageOf = (name: string): string => dirname(name)
const testOf = (name: string): string => name.slice(packageOf(name).length + 1)
const allProving = Object.values(provenBy).flat()
const packages = [...new Set(allProving.map(packageOf))].map((path) => `./${path}`)
const pattern = `^(${[...new Set(allProving.map(testOf))].join('|')})$`

const provingRun = run('go', ['test', '-race', '-count=1', '-json', '-run', pattern, ...packages])
const coverageRun = run('go', ['test', '-race', '-cover', './...'])
const lintRun = run('golangci-lint', ['run', './...'])

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const readResults = (stdout: string): Map<string, string> => {
  const results = new Map<string, string>()
  for (const line of stdout.split('\n')) {
    if (!line.startsWith('{')) continue
    const event = JSON.parse(line) as GoEvent
    if (event.Test === undefined || !['pass', 'fail', 'skip'].includes(event.Action ?? '')) continue
    results.set(
      `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`,
      event.Action ?? '',
    )
  }
  return results
}

const results = provingRun.then((done) => readResults(done.stdout))

const assertProven = async (id: string): Promise<void> => {
  const found = await results
  const { stderr } = await provingRun
  for (const name of provenBy[id] ?? []) {
    assert.equal(found.get(name), 'pass', `${id}: ${name} did not run and pass. ${stderr}`)
  }
  assert.ok((provenBy[id] ?? []).length > 0, `${id} names no Go test`)
}

const assertCoverage = (stdout: string): void => {
  const measured = [...stdout.matchAll(/^ok\s+(\S+).*coverage: ([\d.]+)% of statements/gm)]
  assert.ok(measured.length > 0, `no coverage figures in:\n${stdout}`)
  for (const [, name, percent] of measured) {
    if (name === `${modulePrefix}cmd/guard`) continue
    assert.ok(Number(percent) >= coverageFloor, `${name ?? ''} is at ${percent ?? ''}%`)
  }
}

const readTags = (): Record<string, string[]> => {
  const tags: Record<string, string[]> = {}
  const files = readdirSync(runtime, { recursive: true, encoding: 'utf8' })
  for (const file of files.filter((path) => path.endsWith('_test.go'))) {
    const source = readFileSync(join(runtime, file), 'utf8')
    for (const match of source.matchAll(/\/\/ @obligation ([^\n]+)\nfunc (Test\w+)\(/g)) {
      for (const id of (match[1] ?? '').trim().split(/\s+/)) {
        tags[id] = [...(tags[id] ?? []), `${dirname(file)}/${match[2] ?? ''}`].sort()
      }
    }
  }
  return tags
}

void test('the table of proving tests agrees with the @obligation tags in the Go tests', () => {
  const sorted = Object.fromEntries(
    Object.entries(provenBy).map(([id, names]) => [id, [...names].sort()]),
  )
  assert.deepEqual(readTags(), sorted)
})

void test('AC-1: the example plan decodes, round-trips and refuses an unknown field or another version', async () => {
  await assertProven('AC-1')
})

void test('AC-2: steps start in plan order, and the refund plan in the order of the example stream', async () => {
  await assertProven('AC-2')
})

void test('AC-3: an optional child failing leaves null, a required one cancels its sibling and fails the group', async () => {
  await assertProven('AC-3')
})

void test('AC-4: a gate that fails emits gate.stopped and stops the run, naming the gate', async () => {
  await assertProven('AC-4')
})

void test('AC-5: the refund waits at its approval and an answer of 120 sends 120', async () => {
  await assertProven('AC-5')
})

void test('AC-6: a write that changed after approval is refused at execute time and never sent', async () => {
  await assertProven('AC-6')
})

void test('AC-7: a second answer for a slot is refused with already answered and resumes nothing', async () => {
  await assertProven('AC-7')
})

void test('AC-8: the fallback runs after failed, never after unknown, and a same-id retry resolves unknown', async () => {
  await assertProven('AC-8')
})

void test('AC-9: a write is on record before it leaves, keeps its id across tries and refuses a changed digest', async () => {
  await assertProven('AC-9')
})

void test('AC-10: a second claim of a unique key is refused every time, and the holder may claim it again', async () => {
  await assertProven('AC-10')
})

void test('AC-11: a ten minute wait in fakes mode is shortened', async () => {
  await assertProven('AC-11')
})

void test('AC-12: a delivered event resumes a waiting run once, and another event leaves it waiting', async () => {
  await assertProven('AC-12')
})

void test('AC-13: costs add up exactly', async () => {
  await assertProven('AC-13')
})

void test('AC-14: events are numbered without a gap and validate against events.json through the Go checker', async () => {
  await assertProven('AC-14')
})

void test('AC-15: the stream replays from any seq, follows live exactly once and refuses a bad from', async () => {
  await assertProven('AC-15')
})

void test('AC-16: a fresh engine over the same store finishes a run with no second call for finished steps', async () => {
  await assertProven('AC-16')
})

void test('AC-17: a person settles a parked run once, and the write is not sent again', async () => {
  await assertProven('AC-17')
})

void test('AC-18: a plan with an each step is refused before any step runs', async () => {
  await assertProven('AC-18')
})

void test('AC-19: guard serve lists plans, refuses outside events from elsewhere and stops when cancelled', async () => {
  await assertProven('AC-19')
})

void test('AC-20: lint reports zero issues and every package but main is at 95% coverage or more', async () => {
  const lint = await lintRun
  assert.equal(lint.failed, false, `golangci-lint failed:\n${lint.stdout}${lint.stderr}`)
  assert.match(lint.stdout, /0 issues/)
  const suite = await coverageRun
  assert.equal(suite.failed, false, `go test failed:\n${suite.stdout}${suite.stderr}`)
  assertCoverage(suite.stdout)
})

void test('AC-21: a client starts a run, follows it through the approval and sees completed or a decline', async () => {
  await assertProven('AC-21')
})

void test('AC-22: a read retries any bad worker answer, and a worker gone for the run ends in RUN_ERROR', async () => {
  await assertProven('AC-22')
})

void test('AC-23: no event and no worker request carries a secret value', async () => {
  await assertProven('AC-23')
})

void test('AC-24: bad bodies get 400 on every endpoint and a remote address refuses to start', async () => {
  await assertProven('AC-24')
})

void test('AC-25: an answer raising a value is refused and leaves the slot open, and lowering is accepted', async () => {
  await assertProven('AC-25')
})

void test('AC-26: a failed approval refuses its write even when the plan carries on', async () => {
  await assertProven('AC-26')
})

void test('AC-27: a text/plain, cross-origin or non-loopback Host POST is refused and changes nothing', async () => {
  await assertProven('AC-27')
})

void test('AC-28: a later change needs the earlier approver again before the write runs', async () => {
  await assertProven('AC-28')
})

void test('AC-29: the same settlement twice gets a conflict and the other write stays unknown', async () => {
  await assertProven('AC-29')
})

void test('AC-30: the refund fixture reads order.total as the contract plan does', async () => {
  await assertProven('AC-30')
})

void test('AC-31: a same-named nested step never takes the binding, and a binding never crosses a sub-agent', async () => {
  await assertProven('AC-31')
})

void test('AC-32: a change survives a later change to another field and the write sends the values last approved', async () => {
  await assertProven('AC-32')
})

void test('AC-33: an answer from before a change gets 409 and records nothing, and a missing revision gets 400', async () => {
  await assertProven('AC-33')
})

void test('AC-34: a change below zero or a number held as text raised is refused and the write is not sent', async () => {
  await assertProven('AC-34')
})
