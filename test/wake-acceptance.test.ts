import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProofTests } from './go-proofs/proof-tests.js'
import { goProof } from './go-proofs/runner.js'
import { debts } from './tech-debt/overview.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const engine = 'internal/engine/'
const wakes = 'internal/wakes/'
const driver = 'internal/wakes/eventbridge/'
const guard = 'cmd/guard/'
const pinned = goProof(`${driver}TestAC88TheDriverIsProvenOnlyAgainstTheInProcessFake`)

goProofTests({
  'AC-29: with no process between wakes, a reminder arms the next, the next resumes the run, and each wake deletes itself':
    [
      `${guard}TestAC29WithNoProcessBetweenWakesAReminderArmsTheNextAndTheNextResumesTheRun`,
      `${driver}TestAC87OnceRepeatAndCancelAreSignedRequestsOfTheRightShape`,
    ],
  'AC-83: with serve stopped, the armed reminder, escalation, deadline and park stop fire through guard wake':
    [
      `${guard}TestAC83WithServeStoppedGuardWakeSendsTheReminderAndEscalationAndExpiresTheApproval`,
      `${engine}TestAC83AnApprovalArmsItsReminderEscalationAndDeadlineAndEachFiresThroughItsWake`,
      `${engine}TestAC83ARunParkedAtItsBudgetArmsItsStopAndTheWakeStopsIt`,
    ],
  'AC-84: an agent schedule fires once per time, records an overlap and cancels the wake of a removed route':
    [
      `${guard}TestAC84ServeArmsTheScheduleAndGuardWakeStartsItOnceRecordsAnOverlapAndCancelsAWakeOfARemovedRoute`,
      `${wakes}TestAC84AC85ARepeatedDeliveryIsADuplicateAndARouteStillGoingIsAnOverlap`,
      `${wakes}TestAC84ARemovedRouteCancelsItsOwnWakeAndOnlyARouteWakeIsCancelled`,
      `${wakes}TestAC84AC102AnUnreadableTableOrARouteThisGuardCannotFireFailsTheWakeAndCancelsNothing`,
      `${guard}TestAC84AnUnreadableEntriesFileFailsGuardWakeAndCancelsNothing`,
    ],
  'AC-85: a scheduled knowledge sync fires through guard wake once and records an overlap': [
    `${guard}TestAC85AScheduledSyncFiresThroughGuardWakeOnceForARepeatedDelivery`,
    `${wakes}TestAC84AC85ARepeatedDeliveryIsADuplicateAndARouteStillGoingIsAnOverlap`,
  ],
  'AC-86: the inside default arms nothing and keeps its loops': `${guard}TestAC86TheInsideDefaultArmsNothingAndItsLoopExpiresTheApproval`,
  'AC-87: the driver sends signed create, update and delete requests of the right shape': [
    `${driver}TestAC87OnceRepeatAndCancelAreSignedRequestsOfTheRightShape`,
    `${wakes}TestAC101EveryRouteGetsItsOwnNameAndEachFits64Characters`,
  ],
})

void test('AC-88: RL-0671 is open and the driver is proven only against the in-process fake', async () => {
  const entry = debts().find((debt) => debt.title.startsWith('RL-0671: the B9a wakes'))
  assert.equal(entry?.status, 'open')
  const overview = readFileSync(join(root, 'docs/instructions/tech-debt/overview.md'), 'utf8')
  assert.match(overview, /RL-0671/)
  await pinned()
})

goProofTests({
  'AC-89: the approver sees the approval expired within a minute of its deadline': [
    `${engine}TestAC89AnApproverSeesTheApprovalExpiredWithinAMinuteOfItsDeadline`,
    `${guard}TestAC89TheApproverSeesTheApprovalExpiredAtItsArmedDeadline`,
  ],
  'AC-90: two guard wakes for one route and time start one run': [
    "internal/store/memory/TestStoreConformanceOnTheMemoryStore/28_B9a_AC-90_of_two_guards_claiming_one_wake's_route_and_time_exactly_one_claims_it",
    "internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore/28_B9a_AC-90_of_two_guards_claiming_one_wake's_route_and_time_exactly_one_claims_it",
  ],
})

void test('AC-90: the Postgres store job races two guard wake processes on one store', () => {
  const suite = readFileSync(join(root, 'runtime/cmd/guard/wake_race_test.go'), 'utf8')
  assert.match(suite, /func TestAC90TwoGuardWakesForOneRouteAndTimeStartOneRun/)
  assert.match(suite, /conformance\.PostgresURL/)
})

goProofTests({
  'AC-91: an approval whose wakes cannot be armed is kept, logged and expired by the daily sweep': [
    `${engine}TestAC91AnApprovalWhoseWakesCannotBeArmedIsKeptLoggedAndExpiredByTheDailySweep`,
    `${wakes}TestAC91ArmingTriesThreeTimesWithABoundedBackoffThenLogsTheWakeNotArmed`,
  ],
  'AC-92: a malformed wake exits non-zero and starts and claims nothing': [
    `${wakes}TestAC92AWakePayloadIsReadOnlyWhenItIsAWellFormedWake`,
    `${guard}TestAC92AMalformedWakeExitsNonZeroAndOpensNothing`,
  ],
  'AC-93: a one-time wake under a minute ahead is armed a minute from now': `${driver}TestAC93AOneTimeWakeUnderAMinuteAheadIsArmedAMinuteFromNow`,
  'AC-94: each cadence is the cron and zone that fire as scheduler.Next does': `${driver}TestAC94EachCadenceIsTheCronAndZoneThatFireAsSchedulerNextDoes`,
  'AC-95: a cadence changed on reload is updated with every field and kept once': [
    `${driver}TestAC95ACadenceChangedOnReloadIsCreatedThenUpdatedWithEveryFieldAndKeptOnce`,
    'internal/entries/TestAC95TheWatcherHearsEveryTableSetSwapsIn',
  ],
  'AC-96: a reminder wake after the answer sends no reminder': `${engine}TestAC96AReminderWakeAfterTheAnswerSendsNoReminder`,
  'AC-97: escalation and deadline wakes after the answer change nothing': `${engine}TestAC97EscalationAndDeadlineWakesAfterTheAnswerChangeNothing`,
  'AC-98: a reminder and an escalation delivered twice are each sent once': `${engine}TestAC98AReminderAndAnEscalationDeliveredTwiceAreEachSentOnce`,
  'AC-99: a park wake leaves a run whose budget was raised alone': `${engine}TestAC99AParkWakeLeavesARunWhoseBudgetWasRaisedAlone`,
  'AC-100: a daily sweep delivered twice changes nothing the second time': `${engine}TestAC100ADailySweepDeliveredTwiceChangesNothingTheSecondTime`,
  'AC-101: every wake gets its own name within 64 characters': [
    `${wakes}TestAC101EveryRouteGetsItsOwnNameAndEachFits64Characters`,
    `${wakes}TestAC101ApprovalAndParkWakeNamesFitAndStayApart`,
  ],
  'AC-102: an hourly wake half an hour late starts and one an hour and a half late is missed': [
    `${wakes}TestAC102AnHourlyWakeHalfAnHourLateStartsAndOneAnHourAndAHalfLateIsMissed`,
    `${wakes}TestAC84AC102AnUnreadableTableOrARouteThisGuardCannotFireFailsTheWakeAndCancelsNothing`,
  ],
  'AC-103: a wake off its cadence or too far ahead is refused and claims nothing': [
    `${wakes}TestAC103AWakeOffItsCadenceOrTooFarAheadIsRefusedAndClaimsNothing`,
    `${guard}TestAC103AC110ARefusedWakeExitsNonZeroStartsNothingAndLogsItsOutcome`,
  ],
  'AC-104: the endpoint is https or plain http on this machine only': [
    `${driver}TestAC104TheEndpointIsHttpsOrPlainHttpOnThisMachineOnly`,
    `${guard}TestAC104TheEndpointIsRefusedOnPlainHttpBeyondThisMachine`,
  ],
  'AC-105: each missing setting is named and nothing is armed': [
    `${guard}TestAC105EachMissingSettingIsNamedAndServeAndGuardWakeArmNothing`,
    `${guard}TestAC105EventBridgeWakesAreRefusedOnTheMemoryAndEmbeddedStores`,
  ],
  'AC-106: serve stops when the daily sweep is not armed and keeps serving when a reload arm fails': `${guard}TestAC106ServeStopsWhenTheDailySweepIsNotArmedAndKeepsServingWhenAReloadArmFails`,
  'AC-107: no error text holds the secret, the token or the Authorization header': `${driver}TestAC107NoErrorTextHoldsTheSecretTheTokenOrTheAuthorization`,
  'AC-108: a throttle is retried, a server error gives up after three and a refusal fails at once':
    [
      `${driver}TestAC108AThrottleIsRetriedAServerErrorGivesUpAfterThreeAndARefusalFailsAtOnce`,
      `${driver}TestAC108TheBackoffStartsAt200MillisecondsAndAClosedEndpointIsRetriedThenNamed`,
    ],
  'AC-109: a scheduler request carries no checksum and S3 signs as before':
    'internal/sigv4/TestAC109ASchedulerRequestCarriesNoChecksumAndVerifiesWhileS3SignsAsBefore',
  'AC-110: every wake logs one line with its outcome and exits by it': [
    `${wakes}TestAC110EveryWakeLogsOneLineWithItsKindNameRouteTimeAndOutcome`,
    `${guard}TestAC103AC110ARefusedWakeExitsNonZeroStartsNothingAndLogsItsOutcome`,
    `${guard}TestAC84ServeArmsTheScheduleAndGuardWakeStartsItOnceRecordsAnOverlapAndCancelsAWakeOfARemovedRoute`,
  ],
  'AC-111: an answer after the deadline is refused before the deadline wake runs': `${engine}TestAC111AnAnswerAfterTheDeadlineIsRefusedBeforeTheDeadlineWakeRuns`,
  'AC-112: every schedule carries the retry policy, the target and no dead-letter queue': `${driver}TestAC112EveryScheduleCarriesTheRetryPolicyTheTargetAndNoDeadLetterQueue`,
})

void test('AC-113: the guard command docs give guard wake, its settings, the setup, the policy and the way back', () => {
  const doc = readFileSync(
    join(root, 'docs/modules/guard/features/guard-command/technical.md'),
    'utf8',
  )
  for (const named of [
    '`guard wake`',
    '`--wakes`',
    'AWS_REGION',
    'AWS_ACCESS_KEY_ID',
    'AWS_SECRET_ACCESS_KEY',
    'AWS_SESSION_TOKEN',
    'BAORI_WAKES_GROUP',
    'BAORI_WAKES_TARGET_ARN',
    'BAORI_WAKES_ROLE_ARN',
    'BAORI_DRIVERS_AWS_ENDPOINT',
    '### Setting up AWS by hand',
    'create-schedule-group',
    'scheduler:CreateSchedule',
    'scheduler:UpdateSchedule',
    'scheduler:DeleteSchedule',
    'iam:PassRole',
    '### Switching back to inside',
  ]) {
    assert.ok(doc.includes(named), `technical.md does not name ${named}`)
  }
  const back = doc.slice(doc.indexOf('### Switching back to inside'))
  assert.ok(
    back.indexOf('Delete the schedule group') < back.indexOf('Restart serve with `--wakes inside`'),
  )
})
